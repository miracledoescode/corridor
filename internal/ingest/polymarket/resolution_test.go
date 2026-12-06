package polymarket

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// Real Gamma payloads fetched 2026-12-05 (GET /markets?closed=true...):
// two UMA-resolved (umaResolutionStatus) and two auto-resolved
// (resolutionStatus), one of each winner side.
func TestParseResolutionLiveFixture(t *testing.T) {
	b, err := os.ReadFile("testdata/markets_closed_2026-12-05.json")
	if err != nil {
		t.Fatal(err)
	}
	var page []json.RawMessage
	if err := json.Unmarshal(b, &page); err != nil {
		t.Fatal(err)
	}
	// Winner = clobTokenIds[i] where outcomePrices[i] == "1"; time = closedTime.
	want := map[string]struct {
		tokenPrefix string
		at          string
	}{
		"7411302": {"6436701474", "2026-12-05T02:54:18.619336Z"}, // 76ers vs Hawks → Hawks (index 1)
		"7560045": {"6198773634", "2026-12-04T16:12:57.673516Z"}, // index 0
	}
	got := 0
	for _, raw := range page {
		r, ok := parseResolution(raw)
		if !ok {
			t.Errorf("fixture market not parsed as resolved: %.80s", raw)
			continue
		}
		got++
		if r.VenueMarketID == "" || r.VenueOutcomeID == "" || r.ResolvedAt.IsZero() {
			t.Errorf("incomplete resolution %+v", r)
		}
		if w, ok := want[r.VenueMarketID]; ok {
			if !strings.HasPrefix(r.VenueOutcomeID, w.tokenPrefix) {
				t.Errorf("%s winner %s, want token starting %s", r.VenueMarketID, r.VenueOutcomeID, w.tokenPrefix)
			}
			if at, _ := time.Parse(time.RFC3339Nano, w.at); !r.ResolvedAt.Equal(at) {
				t.Errorf("%s resolved_at %s, want %s", r.VenueMarketID, r.ResolvedAt, at)
			}
		}
	}
	if got != 4 {
		t.Errorf("parsed %d resolutions, want 4", got)
	}
}

func TestParseResolutionRejectsUnresolved(t *testing.T) {
	base := map[string]any{
		"id": "1", "closed": true, "umaResolutionStatus": "resolved",
		"outcomePrices": `["1", "0"]`, "clobTokenIds": `["tA", "tB"]`,
		"closedTime": "2026-12-05 02:54:18.619336+00",
	}
	tests := []struct {
		name string
		edit map[string]any
		ok   bool
	}{
		{"resolved baseline", nil, true},
		{"auto-resolved field", map[string]any{"umaResolutionStatus": "", "resolutionStatus": "resolved"}, true},
		{"not closed", map[string]any{"closed": false}, false},
		{"uma proposed (pending)", map[string]any{"umaResolutionStatus": "proposed"}, false},
		{"no status at all", map[string]any{"umaResolutionStatus": ""}, false},
		{"equal split", map[string]any{"outcomePrices": `["0.5", "0.5"]`}, false},
		{"two winners", map[string]any{"outcomePrices": `["1", "1"]`}, false},
		{"price/token length mismatch", map[string]any{"clobTokenIds": `["tA"]`}, false},
		{"missing closedTime", map[string]any{"closedTime": ""}, false},
		{"garbage closedTime", map[string]any{"closedTime": "yesterday"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := map[string]any{}
			for k, v := range base {
				m[k] = v
			}
			for k, v := range tt.edit {
				m[k] = v
			}
			raw, _ := json.Marshal(m)
			r, ok := parseResolution(raw)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v (%+v)", ok, tt.ok, r)
			}
			if ok && (r.VenueOutcomeID != "tA" || r.VenueMarketID != "1") {
				t.Errorf("got %+v, want market 1 winner tA", r)
			}
		})
	}
}
