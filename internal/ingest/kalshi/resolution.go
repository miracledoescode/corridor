package kalshi

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

// FetchResolutions implements ingest.Resolver. WHY a settled sweep per
// scoped series instead of per-ticker lookups: it costs the same few pages
// however many tickers are pending, and stays inside the scopedSeries
// allowlist (the guardrail that prevents an unscoped sweep).
//
// WHY every settled ticker, not just the pending ids: Kalshi can settle a
// market before its close_time, and such a market is never pending yet (it
// stayed `active` and quoted for weeks, D17). Returning all of them costs no
// extra request; RecordResolutions writes only unresolved markets we store.
// ponytail: only runs while something Kalshi is pending (daily series make
// that ~always true); make the sweep unconditional if that ever stops holding.
func (a *Adapter) FetchResolutions(ctx context.Context, _ []string) ([]ingest.Resolution, error) {
	seen := map[string]bool{}
	// WHY min_close_ts: a series' settled history grows forever and maxPages
	// would silently truncate it. Only the last 7 days can be pending
	// (PendingResolutionIDs), so ask only for those. Verified live: KXF1RACE
	// 157 settled markets → 22 with the bound.
	minClose := a.now().Add(-7 * 24 * time.Hour).Unix()
	var out []ingest.Resolution
	err := a.fetchPages(ctx, fmt.Sprintf("status=settled&min_close_ts=%d", minClose), func(raw json.RawMessage, m kalshiMarket) {
		if seen[m.Ticker] {
			return // one result per ticker
		}
		if r, ok := parseResolution(raw); ok {
			out = append(out, r)
			seen[m.Ticker] = true
		}
	})
	return out, err
}

type kalshiResolution struct {
	Ticker       string `json:"ticker"`
	Status       string `json:"status"`
	Result       string `json:"result"`
	SettlementTS string `json:"settlement_ts"`
}

// isSettledStatus tolerates the same query/response vocabulary drift as
// isOpenStatus: we query status=settled, the response says "finalized".
func isSettledStatus(s string) bool { return s == "finalized" || s == "settled" }

// parseResolution returns the winning outcome ("yes"/"no", our
// venue_outcome_ids for every Kalshi market). Anything else, such as an
// empty or void result, is skipped rather than guessed.
func parseResolution(raw json.RawMessage) (ingest.Resolution, bool) {
	var k kalshiResolution
	if err := json.Unmarshal(raw, &k); err != nil || k.Ticker == "" || !isSettledStatus(k.Status) {
		return ingest.Resolution{}, false
	}
	if k.Result != "yes" && k.Result != "no" {
		return ingest.Resolution{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, k.SettlementTS)
	if err != nil {
		return ingest.Resolution{}, false
	}
	return ingest.Resolution{VenueMarketID: k.Ticker, VenueOutcomeID: k.Result, ResolvedAt: at.UTC()}, true
}
