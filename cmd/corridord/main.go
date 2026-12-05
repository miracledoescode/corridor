// corridord is the one Corridor binary: ingestion supervisor + API.
// Phase 1 wires ingest and /healthz; Phase 3 adds spread + notify.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/miracledoescode/corridor/internal/api"
	"github.com/miracledoescode/corridor/internal/cache"
	"github.com/miracledoescode/corridor/internal/ingest"
	"github.com/miracledoescode/corridor/internal/ingest/kalshi"
	"github.com/miracledoescode/corridor/internal/ingest/polymarket"
	"github.com/miracledoescode/corridor/internal/notify"
	"github.com/miracledoescode/corridor/internal/spread"
	"github.com/miracledoescode/corridor/internal/store"
)

func main() {
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("bad config", "err", err)
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.logLevel}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// WHY wait for the DB instead of crashing: docker's restart policy
	// would also recover us, but a calm retry loop keeps boot logs clean
	// and survives DB restarts mid-deploy without counting as a crash.
	st := mustStore(ctx, cfg, log)
	defer st.Close()

	if cfg.redisURL != "" {
		tb, err := cache.New(cfg.redisURL, log)
		if err != nil {
			// Redis is optional by design — ingestion runs without it.
			log.Warn("redis unavailable, running without top-of-book cache", "err", err)
		} else {
			st.TopBook = tb
			defer tb.Close()
		}
	}

	// Seed the write-time dedup cache from the DB before polling starts, so a
	// restart doesn't re-write a row for every outcome on the first cycle.
	// Best-effort: a failure only costs that one redundant cycle.
	if err := st.WarmDedupCache(ctx); err != nil {
		log.Warn("dedup cache warm failed; first cycle may write redundant rows", "err", err)
	}

	ua := ingest.UserAgent(cfg.userAgentContact)
	venues := []ingest.VenueSpec{
		{
			Adapter:      polymarket.New(cfg.polymarketGammaURL, cfg.polymarketClobURL, ua, log),
			MetaEvery:    cfg.polymarketMetaEvery,
			QuoteEvery:   cfg.quoteEvery,
			ResolveEvery: cfg.resolveEvery,
		},
		{
			Adapter:      kalshi.New(cfg.kalshiBaseURL, ua, log),
			MetaEvery:    cfg.kalshiMetaEvery,
			QuoteEvery:   cfg.quoteEvery,
			ResolveEvery: cfg.resolveEvery,
		},
	}
	sup := ingest.NewSupervisor(st, log, venues)

	// Retention: effectively off (default 36500 days). WHY kept as code:
	// removing it is a separate, reviewed change; the default guarantees
	// quote history is never pruned (prime directive). Solve storage with
	// dedupe/compaction or a plan upgrade, never by deleting quotes.
	go runRetention(ctx, st, cfg.quoteRetentionDays, log)

	// Spread engine (parked, SPREAD_ENABLED). Isolated goroutine: a spread
	// failure never affects quote capture.
	if cfg.spreadEnabled {
		go runSpread(ctx, st, st.TopBook, cfg.spreadEvery, log)
		log.Info("spread engine enabled")
	} else {
		log.Info("spread engine disabled (SPREAD_ENABLED=false)")
	}

	// Telegram alert dispatch (parked). Needs TELEGRAM_ENABLED=true AND a
	// bot token. WHY both: a leftover token in .env must not revive alerts.
	bot := notify.NewBot(cfg.telegramBotToken, cfg.telegramChannelID, cfg.telegramProChatIDs, log)
	if cfg.telegramEnabled && bot.Enabled() {
		dispatcher := notify.NewDispatcher(&storeAlertAdapter{st}, bot, log, cfg.notifyEvery)
		go func() {
			if err := dispatcher.Run(ctx); err != nil && ctx.Err() == nil {
				log.Error("notify dispatcher stopped", "err", err)
			}
		}()
		log.Info("telegram notify enabled", "channel", cfg.telegramChannelID, "pro_chats", len(cfg.telegramProChatIDs))
	} else {
		log.Info("telegram notify disabled", "telegram_enabled", cfg.telegramEnabled, "token_set", bot.Enabled())
	}

	srv := api.NewServer(":"+cfg.port, st, sup, log)
	go func() {
		log.Info("api listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("api server failed", "err", err)
		}
	}()

	log.Info("supervisor starting", "venues", len(venues))
	sup.Run(ctx)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("corridord stopped")
}

// runSpread computes cross-venue spreads for EXACT matches on every tick.
// Completely isolated from ingestion — a panic or error here never affects
// quote capture (prime directive).
//
// WHY a polling loop instead of event-driven: quote writes are deduped and
// asynchronous; there's no reliable "new quote" signal to react to. A
// 30s poll is simple, predictable, and fast enough for arbs that persist
// for minutes.
func runSpread(ctx context.Context, st *store.Store, tb *cache.TopBook, every time.Duration, log *slog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("spread loop panicked", "err", r)
		}
	}()

	calc := spread.NewCalculator(log)
	tick := time.NewTicker(every)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			runSpreadOnce(ctx, st, tb, calc, log)
		}
	}
}

func runSpreadOnce(ctx context.Context, st *store.Store, tb *cache.TopBook, calc *spread.Calculator, log *slog.Logger) {
	matches, err := st.ExactMatchesForSpreads(ctx)
	if err != nil {
		log.Error("spread: failed to fetch matches", "err", err)
		return
	}
	if len(matches) == 0 {
		return
	}

	for _, m := range matches {
		// Build SideInputs from the match. For binary markets, we look for
		// "Yes"/"No" outcomes and fetch their latest prices from Redis cache
		// (falling back to no-price which skips the direction).
		sideA := buildSideInput(ctx, m.MarketA, tb, st)
		sideB := buildSideInput(ctx, m.MarketB, tb, st)

		feeA, _ := st.VenueFeeModel(ctx, m.MarketA.VenueSlug)
		feeB, _ := st.VenueFeeModel(ctx, m.MarketB.VenueSlug)
		sideA.FeeModel = feeA
		sideB.FeeModel = feeB

		input := spread.MatchInput{
			MatchID: m.MatchID,
			EventID: m.EventID,
			SideA:   sideA,
			SideB:   sideB,
		}
		results := calc.Compute(input)
		for _, r := range results {
			if !r.IsArb {
				continue
			}
			if err := writeArbAlert(ctx, st, r); err != nil {
				log.Error("spread: failed to write alert", "match_id", r.MatchID, "err", err)
			} else {
				edgePct, _ := r.NetSpread.Float64()
				log.Info("arb detected",
					"match_id", r.MatchID,
					"venue_a", r.VenueA,
					"venue_b", r.VenueB,
					"net_edge", edgePct,
				)
			}
		}
	}
}

// buildSideInput constructs a SideInput for the spread calculator from a
// MatchSide's outcomes. For binary markets, it identifies the Yes and No
// outcomes and fetches their latest prices from the Redis top-of-book cache.
func buildSideInput(ctx context.Context, side store.MatchSide, tb *cache.TopBook, st *store.Store) spread.SideInput {
	si := spread.SideInput{
		VenueSlug: side.VenueSlug,
		Title:     side.Title,
	}
	for _, o := range side.Outcomes {
		var entry cache.Entry
		var found bool
		if tb != nil {
			entry, found = tb.Get(ctx, side.VenueSlug, side.VenueMarketID, o.VenueOutcomeID)
		}
		label := o.Label
		switch {
		case isYes(label):
			if found {
				si.YesPrice = priceFromEntry(entry)
			}
		case isNo(label):
			if found {
				si.NoPrice = priceFromEntry(entry)
			}
		}
	}
	return si
}

func isYes(label string) bool {
	l := label
	return l == "Yes" || l == "yes" || l == "YES"
}

func isNo(label string) bool {
	l := label
	return l == "No" || l == "no" || l == "NO"
}

// priceFromEntry returns the best available price from a cache entry.
// Prefers Last, falls back to Bid, then Ask.
func priceFromEntry(e cache.Entry) string {
	if e.Last != "" {
		return e.Last
	}
	if e.Bid != "" {
		return e.Bid
	}
	return e.Ask
}

func writeArbAlert(ctx context.Context, st *store.Store, r spread.SpreadResult) error {
	var execFloat float64
	if r.ExecutableSize != nil {
		execFloat, _ = r.ExecutableSize.Float64()
	}

	payload := notify.AlertPayload{
		VenueA:   r.VenueA,
		VenueB:   r.VenueB,
		TitleA:   r.TitleA,
		TitleB:   r.TitleB,
		YesPrice: ratToStr(r.YesPriceA),
		NoPrice:  ratToStr(r.NoPriceB),
		NetEdge:  ratToStr(r.NetSpread),
		ExecSize: big.NewFloat(execFloat).Text('f', 0),
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	netEdge, _ := store.NumericFromString(ratToStr(r.NetSpread))
	_, err = st.InsertAlert(ctx, "arb", r.EventID, payloadJSON, netEdge)
	return err
}

func ratToStr(r *big.Rat) string {
	if r == nil {
		return "0"
	}
	f, _ := r.Float64()
	return big.NewFloat(f).Text('f', 5)
}

// runRetention deletes quotes older than days, once on startup and then
// every 24h, until ctx is cancelled. Failures are logged, never fatal —
// ingestion must not stop because a prune failed (prime directive).
func runRetention(ctx context.Context, st *store.Store, days int, log *slog.Logger) {
	prune := func() {
		n, err := st.DeleteQuotesOlderThan(ctx, days)
		if err != nil {
			log.Error("quote retention failed", "err", err, "retention_days", days)
			return
		}
		log.Info("quote retention", "deleted", n, "retention_days", days)
	}

	prune() // once at startup
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			prune()
		}
	}
}

func mustStore(ctx context.Context, cfg config, log *slog.Logger) *store.Store {
	for attempt := 0; ; attempt++ {
		st, err := store.New(ctx, cfg.dbURL, log)
		if err == nil {
			if err := store.Migrate(cfg.dbURL); err != nil {
				log.Error("migrations failed", "err", err)
				st.Close()
				os.Exit(1) // a bad migration needs a human, not a retry loop
			}
			return st
		}
		wait := ingest.Backoff(attempt, time.Second, 30*time.Second)
		log.Warn("db not ready, retrying", "err", err, "retry_in", wait.String())
		select {
		case <-ctx.Done():
			log.Info("shutdown requested before db came up")
			os.Exit(0)
		case <-time.After(wait):
		}
	}
}

// storeAlertAdapter adapts *store.Store to the notify.AlertStore interface.
// WHY an adapter instead of making Store implement the interface directly:
// the notify package defines its own RawAlert type (with []byte payload),
// while the store package uses its own Alert type (with json.RawMessage +
// pgtype.Numeric). Keeping each package's types self-contained avoids a
// circular dependency.
type storeAlertAdapter struct {
	st *store.Store
}

func (a *storeAlertAdapter) UndispatchedAlerts(ctx context.Context) ([]notify.RawAlert, error) {
	alerts, err := a.st.UndispatchedAlerts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]notify.RawAlert, len(alerts))
	for i, al := range alerts {
		var netEdge string
		if al.NetEdge.Valid {
			netEdge = al.NetEdge.Int.String()
			// reconstruct decimal from pgtype.Numeric
			if al.NetEdge.Exp < 0 {
				// Use the full numeric representation
				f, _ := store.NumericToFloat(al.NetEdge)
				netEdge = big.NewFloat(f).Text('f', 5)
			}
		}
		out[i] = notify.RawAlert{
			ID:        al.ID,
			Kind:      al.Kind,
			EventID:   al.EventID,
			Payload:   []byte(al.Payload),
			NetEdge:   netEdge,
			CreatedAt: al.CreatedAt,
		}
	}
	return out, nil
}

func (a *storeAlertAdapter) MarkAlertDispatched(ctx context.Context, id int64) error {
	return a.st.MarkAlertDispatched(ctx, id)
}
