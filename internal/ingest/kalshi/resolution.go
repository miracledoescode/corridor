package kalshi

import (
	"encoding/json"
	"time"

	"github.com/miracledoescode/corridor/internal/ingest"
)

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
