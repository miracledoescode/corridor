package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

// TestMarketUpsertSkipsUnchangedRows guards against markets churn: the
// metadata loop re-sends every swept market each ~60s, and rewriting the
// row each time re-TOASTs `raw` and bloats the table (handoff item 2).
// A row is rewritten only when a normalized field changes, or once a day so
// `raw` stays reasonably fresh. Uses xmin (the inserting transaction id): it
// changes if and only if the row was rewritten.
func TestMarketUpsertSkipsUnchangedRows(t *testing.T) {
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
		_, _ = st.pool.Exec(ctx, `DELETE FROM outcomes WHERE venue_outcome_id LIKE 'churn-%'`)
		_, _ = st.pool.Exec(ctx, `DELETE FROM markets WHERE venue_market_id = 'churn-market'`)
	}
	cleanup()
	defer cleanup()

	closeTime := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	m := ingest.Market{
		VenueMarketID:      "churn-market",
		Title:              "Will churn stop?",
		ResolutionCriteria: "Resolves YES if n_tup_upd stays flat.",
		CloseTime:          &closeTime,
		Status:             "active",
		Raw:                json.RawMessage(`{"id":"churn-market","volume24hr":1}`),
		Outcomes: []ingest.Outcome{
			{VenueOutcomeID: "churn-yes", Label: "Yes"},
			{VenueOutcomeID: "churn-no", Label: "No"},
		},
	}
	upsert := func(m ingest.Market) {
		t.Helper()
		if _, err := st.UpsertMarkets(ctx, "polymarket", []ingest.Market{m}); err != nil {
			t.Fatal(err)
		}
	}
	marketXmin := func() string {
		t.Helper()
		var x string
		if err := st.pool.QueryRow(ctx,
			`SELECT xmin::text FROM markets WHERE venue_market_id = 'churn-market'`).Scan(&x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	outcomeXmin := func() string {
		t.Helper()
		var x string
		if err := st.pool.QueryRow(ctx,
			`SELECT string_agg(xmin::text, ',' ORDER BY venue_outcome_id) FROM outcomes
			 WHERE venue_outcome_id LIKE 'churn-%'`).Scan(&x); err != nil {
			t.Fatal(err)
		}
		return x
	}

	upsert(m)
	x0, o0 := marketXmin(), outcomeXmin()

	// 1. Identical second pass: nothing rewritten.
	upsert(m)
	if x := marketXmin(); x != x0 {
		t.Errorf("identical pass rewrote market row (xmin %s -> %s)", x0, x)
	}
	if o := outcomeXmin(); o != o0 {
		t.Errorf("identical pass rewrote outcome rows (xmin %s -> %s)", o0, o)
	}

	// 2. Only volatile raw fields moved (volume/prices live in quotes):
	// nothing rewritten.
	volatile := m
	volatile.Raw = json.RawMessage(`{"id":"churn-market","volume24hr":999}`)
	upsert(volatile)
	if x := marketXmin(); x != x0 {
		t.Errorf("volatile-only raw change rewrote market row (xmin %s -> %s)", x0, x)
	}

	// 3. A normalized field changed: row rewritten, latest raw stored.
	renamed := volatile
	renamed.Title = "Will churn stop? (edited)"
	upsert(renamed)
	x1 := marketXmin()
	if x1 == x0 {
		t.Error("title change did not rewrite the market row")
	}
	var title, vol string
	if err := st.pool.QueryRow(ctx,
		`SELECT title, raw->>'volume24hr' FROM markets WHERE venue_market_id = 'churn-market'`).Scan(&title, &vol); err != nil {
		t.Fatal(err)
	}
	if title != renamed.Title || vol != "999" {
		t.Errorf("after title change got title=%q raw.volume24hr=%q, want %q and 999", title, vol, renamed.Title)
	}

	// 4. Row older than the daily refresh window: rewritten even if unchanged,
	// so raw is never more than ~a day stale while the market is swept.
	if _, err := st.pool.Exec(ctx,
		`UPDATE markets SET last_seen = now() - interval '25 hours' WHERE venue_market_id = 'churn-market'`); err != nil {
		t.Fatal(err)
	}
	x2 := marketXmin()
	upsert(renamed)
	if x := marketXmin(); x == x2 {
		t.Error("row past the 24h refresh window was not rewritten")
	}

	// 5. An outcome label changed: that outcome is rewritten.
	o1 := outcomeXmin()
	relabeled := renamed
	relabeled.Outcomes = []ingest.Outcome{
		{VenueOutcomeID: "churn-yes", Label: "Yes (edited)"},
		{VenueOutcomeID: "churn-no", Label: "No"},
	}
	upsert(relabeled)
	if o := outcomeXmin(); o == o1 {
		t.Error("label change did not rewrite the outcome row")
	}
}
