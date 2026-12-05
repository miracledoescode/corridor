package polymarket

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

// resolveBatchSize: ids per Gamma request. Verified: 50 ids with limit=50
// returns all 50. Each request shares the venue's 1 req/s cap with /books.
const resolveBatchSize = 50

// FetchResolutions implements ingest.Resolver: looks up our markets by id
// (closed=true is required, or Gamma returns []) and keeps only those with
// a verified single winner.
func (a *Adapter) FetchResolutions(ctx context.Context, venueMarketIDs []string) ([]ingest.Resolution, error) {
	var out []ingest.Resolution
	for start := 0; start < len(venueMarketIDs); start += resolveBatchSize {
		batch := venueMarketIDs[min(start, len(venueMarketIDs)):min(start+resolveBatchSize, len(venueMarketIDs))]
		q := url.Values{"closed": {"true"}, "limit": {strconv.Itoa(len(batch))}, "id": batch}
		var page []json.RawMessage
		if err := a.client.GetJSON(ctx, a.gammaURL+"/markets?"+q.Encode(), &page); err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			// WHY continue: one failed batch must not throw away the others'
			// results; its markets stay pending and are retried next sweep.
			a.log.Warn("gamma resolutions batch failed, continuing", "offset", start, "err", err)
			continue
		}
		for _, raw := range page {
			if r, ok := parseResolution(raw); ok {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// gammaResolution is the subset of a closed Gamma market that says how it
// resolved. Field meanings verified on real payloads (docs/resolution-fields.md).
type gammaResolution struct {
	ID                  string `json:"id"`
	Closed              bool   `json:"closed"`
	UMAResolutionStatus string `json:"umaResolutionStatus"` // UMA-oracle markets
	ResolutionStatus    string `json:"resolutionStatus"`    // auto-resolved markets
	OutcomePrices       string `json:"outcomePrices"`       // JSON-encoded, e.g. "[\"1\", \"0\"]"
	ClobTokenIDs        string `json:"clobTokenIds"`        // JSON-encoded, parallel to outcomePrices
	ClosedTime          string `json:"closedTime"`          // "2026-12-05 02:54:18.619336+00"
}

// closedTimeLayout matches Gamma's closedTime, which is Postgres text
// output, not RFC3339.
const closedTimeLayout = "2006-01-02 15:04:05.999999-07"

// parseResolution returns the market's single winning outcome. ok is false
// unless the venue says it is resolved AND exactly one outcome settled at 1
// with every other at 0. WHY so strict: a wrong resolution silently corrupts
// every score computed from it; a missing one is just retried later.
// Equal splits and pending (e.g. UMA "proposed") markets are skipped.
func parseResolution(raw json.RawMessage) (ingest.Resolution, bool) {
	var g gammaResolution
	if err := json.Unmarshal(raw, &g); err != nil || g.ID == "" || !g.Closed {
		return ingest.Resolution{}, false
	}
	if g.UMAResolutionStatus != "resolved" && g.ResolutionStatus != "resolved" {
		return ingest.Resolution{}, false
	}
	var prices, tokens []string
	if json.Unmarshal([]byte(g.OutcomePrices), &prices) != nil ||
		json.Unmarshal([]byte(g.ClobTokenIDs), &tokens) != nil ||
		len(prices) != len(tokens) || len(prices) == 0 {
		return ingest.Resolution{}, false
	}
	winner := ""
	for i, p := range prices {
		switch p {
		case "1":
			if winner != "" {
				return ingest.Resolution{}, false
			}
			winner = tokens[i]
		case "0":
		default:
			return ingest.Resolution{}, false // split or partial payout
		}
	}
	at, err := time.Parse(closedTimeLayout, g.ClosedTime)
	if winner == "" || err != nil {
		return ingest.Resolution{}, false
	}
	return ingest.Resolution{VenueMarketID: g.ID, VenueOutcomeID: winner, ResolvedAt: at.UTC()}, true
}
