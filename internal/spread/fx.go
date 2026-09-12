package spread

import (
	"context"
	"log/slog"
	"math/big"
	"time"
)

// FXStore defines the interface for persisting FX rates.
type FXStore interface {
	UpsertFXRate(ctx context.Context, pair, source string, rate *big.Rat, t time.Time) error
	LatestFXRate(ctx context.Context, pair string) (*big.Rat, error)
}

// FXPoller periodically fetches the USDT/NGN parallel rate and writes it
// to the fx_rates table. This is infrastructure for Phase 3 Nigeria/Bayse
// cross-border arb detection.
//
// For now, this is a stub that defines the interface. The actual P2P rate
// source (Binance, Bybit, or manual) will be wired when Bayse is added.
// The structure is here so the spread engine can already query fx_rates.
type FXPoller struct {
	store    FXStore
	log      *slog.Logger
	interval time.Duration
	pair     string // e.g. "USDNGN_PARALLEL"
}

// NewFXPoller creates a new FXPoller.
func NewFXPoller(store FXStore, log *slog.Logger, interval time.Duration) *FXPoller {
	return &FXPoller{
		store:    store,
		log:      log,
		interval: interval,
		pair:     "USDNGN_PARALLEL",
	}
}

// Run polls until ctx is cancelled. Stub for now — logs that FX polling
// is not yet configured and returns nil.
// WHY: We define the interface now for Phase 3 readiness but leave the HTTP implementation stubbed until Bayse is added.
func (p *FXPoller) Run(ctx context.Context) error {
	p.log.Info("FX polling is not yet configured, exiting poller", slog.String("pair", p.pair))
	return nil
}
