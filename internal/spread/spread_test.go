package spread

import (
	"log/slog"
	"math/big"
	"os"
	"testing"
)

func TestCalculator_Compute(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	calc := NewCalculator(log)

	tests := []struct {
		name       string
		match      MatchInput
		wantArb    bool
		wantNetStr string
	}{
		{
			name: "Basic arb",
			match: MatchInput{
				MatchID: 1,
				SideA: SideInput{
					VenueSlug: "polymarket",
					Title:     "Market A",
					FeeModel:  FeeModel{Type: "none"},
					YesPrice:  "0.42",
					NoPrice:   "0.58",
					Liquidity: "1000",
				},
				SideB: SideInput{
					VenueSlug: "kalshi",
					Title:     "Market B",
					FeeModel:  FeeModel{Type: "none"},
					YesPrice:  "0.45",
					NoPrice:   "0.55",
					Liquidity: "500",
				},
			},
			wantArb:    true,
			wantNetStr: "3/100", // 0.03
		},
		{
			name: "No arb",
			match: MatchInput{
				MatchID: 2,
				SideA: SideInput{
					VenueSlug: "polymarket",
					YesPrice:  "0.55",
					NoPrice:   "0.45",
				},
				SideB: SideInput{
					VenueSlug: "kalshi",
					YesPrice:  "0.55",
					NoPrice:   "0.45",
				},
			},
			wantArb: false,
		},
		{
			name: "With fees",
			match: MatchInput{
				MatchID: 3,
				SideA: SideInput{
					VenueSlug: "polymarket",
					FeeModel:  FeeModel{Type: "none"},
					YesPrice:  "0.42",
					NoPrice:   "0.58",
				},
				SideB: SideInput{
					VenueSlug: "kalshi",
					FeeModel:  FeeModel{Type: "percentage", Taker: 0.01},
					YesPrice:  "0.45",
					NoPrice:   "0.55",
				},
			},
			wantArb:    true,
			wantNetStr: "1/50", // 0.02
		},
		{
			name: "Fees kill the arb",
			match: MatchInput{
				MatchID: 4,
				SideA: SideInput{
					VenueSlug: "polymarket",
					FeeModel:  FeeModel{Type: "none"},
					YesPrice:  "0.48",
					NoPrice:   "0.52",
				},
				SideB: SideInput{
					VenueSlug: "kalshi",
					FeeModel:  FeeModel{Type: "percentage", Taker: 0.05},
					YesPrice:  "0.50",
					NoPrice:   "0.50",
				},
			},
			wantArb: false,
		},
		{
			name: "Empty prices",
			match: MatchInput{
				MatchID: 5,
				SideA: SideInput{
					YesPrice: "",
					NoPrice:  "",
				},
				SideB: SideInput{
					YesPrice: "0.50",
					NoPrice:  "0.50",
				},
			},
			wantArb: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calc.Compute(tt.match)
			if tt.wantArb {
				if len(got) == 0 {
					t.Fatalf("Compute() returned 0 results, want arb")
				}
				res := got[0]
				wantNet, _ := new(big.Rat).SetString(tt.wantNetStr)
				if res.NetSpread.Cmp(wantNet) != 0 {
					t.Errorf("Compute() NetSpread = %v, want %v", res.NetSpread, wantNet)
				}
				if !res.IsArb {
					t.Errorf("Compute() IsArb = false, want true")
				}
			} else {
				if len(got) > 0 {
					t.Errorf("Compute() returned results when no arb expected: %v", got)
				}
			}
		})
	}
}
