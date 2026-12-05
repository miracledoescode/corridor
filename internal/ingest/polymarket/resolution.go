package polymarket

import (
	"encoding/json"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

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
