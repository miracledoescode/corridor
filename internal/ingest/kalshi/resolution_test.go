package kalshi

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Real payloads fetched 2026-12-05 via GET /markets?status=settled: the
// response reports status "finalized" (query vocabulary differs, like
// open/active), result "yes"/"no", settlement_ts RFC3339.
func TestParseResolutionLiveFixture(t *testing.T) {
	b, err := os.ReadFile("testdata/markets_settled_2026-12-05.json")
	if err != nil {
		t.Fatal(err)
	}
	var p marketsPage
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"KXF1RACE-QATA26-ANT":        "yes",
		"KXF1RACE-QATA26-VER":        "no",
		"KXBTCD-26DEC0419-T41099.99": "yes",
	}
	at, _ := time.Parse(time.RFC3339Nano, "2026-12-05T00:02:04.144239Z")
	for _, raw := range p.Markets {
		r, ok := parseResolution(raw)
		if !ok {
			t.Errorf("fixture market not parsed as resolved: %.80s", raw)
			continue
		}
		if w := want[r.VenueMarketID]; r.VenueOutcomeID != w {
			t.Errorf("%s winner %q, want %q", r.VenueMarketID, r.VenueOutcomeID, w)
		}
		if r.VenueMarketID == "KXBTCD-26DEC0419-T41099.99" && !r.ResolvedAt.Equal(at) {
			t.Errorf("resolved_at %s, want %s", r.ResolvedAt, at)
		}
		delete(want, r.VenueMarketID)
	}
	if len(want) != 0 {
		t.Errorf("not parsed: %v", want)
	}
}

func TestParseResolutionRejectsUnresolved(t *testing.T) {
	tests := []struct {
		name, status, result, ts string
		ok                       bool
	}{
		{"finalized yes", "finalized", "yes", "2026-12-05T00:02:04Z", true},
		{"settled no", "settled", "no", "2026-12-05T00:02:04Z", true},
		{"closed, not settled", "closed", "", "", false},
		{"still active", "active", "", "", false},
		{"void/unknown result", "finalized", "void", "2026-12-05T00:02:04Z", false},
		{"empty result", "finalized", "", "2026-12-05T00:02:04Z", false},
		{"missing settlement_ts", "finalized", "yes", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]string{
				"ticker": "T1", "status": tt.status, "result": tt.result, "settlement_ts": tt.ts,
			})
			r, ok := parseResolution(raw)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v (%+v)", ok, tt.ok, r)
			}
			if ok && (r.VenueMarketID != "T1" || r.VenueOutcomeID != tt.result) {
				t.Errorf("got %+v", r)
			}
		})
	}
}
