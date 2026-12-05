package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

// TestMetadataPassClosesExpiredMarkets: each venue's metadata write marks
// that venue's recently-expired markets closed (handoff item 3). Markets
// expired longer ago than the window are left for the approved backfill
// (docs/sql/2026-12-05-close-expired-markets.sql), so a deploy can never run
// a bulk UPDATE on prod by itself.
func TestMetadataPassClosesExpiredMarkets(t *testing.T) {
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
		_, _ = st.pool.Exec(ctx, `DELETE FROM outcomes WHERE venue_outcome_id LIKE 'lc-%'`)
		_, _ = st.pool.Exec(ctx, `DELETE FROM markets WHERE venue_market_id LIKE 'lc-%'`)
	}
	cleanup()
	defer cleanup()

	type row struct {
		id     string
		close  time.Duration // close_time relative to now
		status string
	}
	seed := []row{
		{"future", 48 * time.Hour, "active"},
		{"expired-10m", -10 * time.Minute, "active"},
		{"expired-2h", -2 * time.Hour, "active"}, // backfill territory
		{"already-closed", -10 * time.Minute, "closed"},
		{"no-close-time", 0, "active"},
	}
	for _, venue := range []string{"polymarket", "kalshi"} {
		for _, r := range seed {
			var closeTime any
			if r.close != 0 {
				closeTime = time.Now().Add(r.close)
			}
			if _, err := st.pool.Exec(ctx, `
				INSERT INTO markets (venue_id, venue_market_id, title, close_time, status, raw)
				SELECT id, $2, $2, $3, $4, '{}' FROM venues WHERE slug = $1`,
				venue, "lc-"+venue+"-"+r.id, closeTime, r.status); err != nil {
				t.Fatal(err)
			}
		}
	}
	status := func(venue, id string) string {
		t.Helper()
		var s string
		if err := st.pool.QueryRow(ctx, `SELECT status FROM markets WHERE venue_market_id = $1`,
			"lc-"+venue+"-"+id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	trigger := func(venue string) ingest.Market {
		ct := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
		return ingest.Market{
			VenueMarketID: "lc-" + venue + "-trigger", Title: "trigger", CloseTime: &ct,
			Status: "active", Raw: json.RawMessage(`{}`),
			Outcomes: []ingest.Outcome{{VenueOutcomeID: "lc-" + venue + "-yes", Label: "Yes"}},
		}
	}

	// Polymarket's metadata pass closes only Polymarket rows (venue isolation).
	if _, err := st.UpsertMarkets(ctx, "polymarket", []ingest.Market{trigger("polymarket")}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"future": "active", "expired-10m": "closed", "expired-2h": "active",
		"already-closed": "closed", "no-close-time": "active",
	}
	for id, w := range want {
		if got := status("polymarket", id); got != w {
			t.Errorf("polymarket %s: status %q, want %q", id, got, w)
		}
	}
	if got := status("kalshi", "expired-10m"); got != "active" {
		t.Errorf("kalshi expired-10m closed by polymarket's pass (status %q): venue isolation broken", got)
	}

	// Kalshi's own pass closes Kalshi rows the same way; re-running is a no-op.
	for i := 0; i < 2; i++ {
		if _, err := st.UpsertMarkets(ctx, "kalshi", []ingest.Market{trigger("kalshi")}); err != nil {
			t.Fatal(err)
		}
	}
	for id, w := range want {
		if got := status("kalshi", id); got != w {
			t.Errorf("kalshi %s: status %q, want %q", id, got, w)
		}
	}

	// A venue extending a closed market's close_time reopens it: the adapter
	// only sends open markets, so "active" with a future close wins.
	reopened := trigger("polymarket")
	reopened.VenueMarketID = "lc-polymarket-expired-10m"
	reopened.Outcomes = []ingest.Outcome{{VenueOutcomeID: "lc-polymarket-reopen-yes", Label: "Yes"}}
	if _, err := st.UpsertMarkets(ctx, "polymarket", []ingest.Market{reopened}); err != nil {
		t.Fatal(err)
	}
	if got := status("polymarket", "expired-10m"); got != "active" {
		t.Errorf("reopened market status %q, want active", got)
	}
}
