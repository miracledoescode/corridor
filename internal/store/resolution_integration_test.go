package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"testing"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

// TestRecordResolutions covers handoff item 4's store side: which markets are
// pending, recording a single winner idempotently, never recording an unknown
// winner, and a resolved market never being rewritten or reopened.
func TestRecordResolutions(t *testing.T) {
	dbURL := testDBURL(t)
	ctx := context.Background()
	if err := Migrate(dbURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := New(ctx, dbURL, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cleanup := func() {
		_, _ = st.pool.Exec(ctx, `UPDATE markets SET resolved_outcome_id = NULL WHERE venue_market_id LIKE 'rs-%'`)
		_, _ = st.pool.Exec(ctx, `DELETE FROM outcomes WHERE market_id IN (SELECT id FROM markets WHERE venue_market_id LIKE 'rs-%')`)
		_, _ = st.pool.Exec(ctx, `DELETE FROM markets WHERE venue_market_id LIKE 'rs-%'`)
	}
	cleanup()
	defer cleanup()

	mk := func(id string, close time.Duration) ingest.Market {
		ct := time.Now().Add(close).UTC().Truncate(time.Second)
		return ingest.Market{
			VenueMarketID: id, Title: id, CloseTime: &ct, Status: "active", Raw: json.RawMessage(`{}`),
			Outcomes: []ingest.Outcome{{VenueOutcomeID: "yes", Label: "Yes"}, {VenueOutcomeID: "no", Label: "No"}},
		}
	}
	// Seed through the real upsert. Past close_times are fine here: the store
	// does not re-check them (adapters do).
	if _, err := st.UpsertMarkets(ctx, "kalshi", []ingest.Market{
		mk("rs-closed-1h", -time.Hour),
		mk("rs-closed-2h", -2*time.Hour),
		mk("rs-old-10d", -10*24*time.Hour),
		mk("rs-open", 24*time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	pending, err := st.PendingResolutionIDs(ctx, "kalshi")
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	for _, id := range pending {
		if len(id) > 3 && id[:3] == "rs-" {
			mine = append(mine, id)
		}
	}
	sort.Strings(mine)
	if want := []string{"rs-closed-1h", "rs-closed-2h"}; len(mine) != 2 || mine[0] != want[0] || mine[1] != want[1] {
		t.Fatalf("pending = %v, want %v (expired within 7d, unresolved)", mine, want)
	}

	at := time.Date(2026, 12, 5, 0, 2, 4, 144239000, time.UTC)
	batch := []ingest.Resolution{
		{VenueMarketID: "rs-closed-1h", VenueOutcomeID: "no", ResolvedAt: at},
		{VenueMarketID: "rs-closed-2h", VenueOutcomeID: "void", ResolvedAt: at}, // unknown outcome
		{VenueMarketID: "rs-not-ours", VenueOutcomeID: "yes", ResolvedAt: at},   // not in DB
		{VenueMarketID: "rs-open", VenueOutcomeID: "yes", ResolvedAt: at},       // settled early, never pending
	}
	n, err := st.RecordResolutions(ctx, "kalshi", batch)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("recorded %d, want 2 (the known winners, incl. the early settle)", n)
	}
	var earlyStatus string
	if err := st.pool.QueryRow(ctx, `SELECT status FROM markets WHERE venue_market_id = 'rs-open'`).Scan(&earlyStatus); err != nil || earlyStatus != "closed" {
		t.Errorf("early-settled market status = %q (err %v), want closed", earlyStatus, err)
	}
	var label, status string
	var gotAt time.Time
	if err := st.pool.QueryRow(ctx, `
		SELECT o.label, m.status, m.resolved_at FROM markets m
		JOIN outcomes o ON o.id = m.resolved_outcome_id
		WHERE m.venue_market_id = 'rs-closed-1h'`).Scan(&label, &status, &gotAt); err != nil {
		t.Fatal(err)
	}
	if label != "No" || status != "closed" || !gotAt.Equal(at) {
		t.Errorf("got winner=%q status=%q resolved_at=%s, want No/closed/%s", label, status, gotAt, at)
	}
	var unresolved bool
	if err := st.pool.QueryRow(ctx,
		`SELECT resolved_at IS NULL AND resolved_outcome_id IS NULL FROM markets WHERE venue_market_id = 'rs-closed-2h'`).Scan(&unresolved); err != nil {
		t.Fatal(err)
	}
	if !unresolved {
		t.Error("unknown winner must record nothing")
	}

	// Idempotent, and a recorded result is never overwritten.
	flip := []ingest.Resolution{{VenueMarketID: "rs-closed-1h", VenueOutcomeID: "yes", ResolvedAt: at.Add(time.Hour)}}
	if n, err := st.RecordResolutions(ctx, "kalshi", flip); err != nil || n != 0 {
		t.Errorf("second record wrote %d rows (err %v), want 0", n, err)
	}
	// Resolved market leaves the pending set.
	pending, _ = st.PendingResolutionIDs(ctx, "kalshi")
	for _, id := range pending {
		if id == "rs-closed-1h" {
			t.Error("resolved market still pending")
		}
	}
	// The metadata upsert never reopens or rewrites a resolved market.
	reopen := mk("rs-closed-1h", 48*time.Hour)
	reopen.Title = "changed"
	if _, err := st.UpsertMarkets(ctx, "kalshi", []ingest.Market{reopen}); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := st.pool.QueryRow(ctx,
		`SELECT title, status FROM markets WHERE venue_market_id = 'rs-closed-1h'`).Scan(&title, &status); err != nil {
		t.Fatal(err)
	}
	if title != "rs-closed-1h" || status != "closed" {
		t.Errorf("resolved market rewritten by upsert: title=%q status=%q", title, status)
	}
	// Empty batch is a no-op.
	if n, err := st.RecordResolutions(ctx, "kalshi", nil); err != nil || n != 0 {
		t.Errorf("empty batch: n=%d err=%v", n, err)
	}
}
