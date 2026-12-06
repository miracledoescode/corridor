package spread

import (
	"math/big"
	"testing"
)

func TestParseFeeModel(t *testing.T) {
	tests := []struct {
		name    string
		raw     []byte
		wantT   string
		wantTkr float64
		wantErr bool
	}{
		{"empty", []byte(`{}`), "none", 0, false},
		{"none", []byte(`{"type": "none"}`), "none", 0, false},
		{"percentage", []byte(`{"type": "percentage", "taker": 0.01}`), "percentage", 0.01, false},
		{"invalid", []byte(`{invalid`), "", 0, true},
		{"nil", nil, "none", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFeeModel(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseFeeModel() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if got.Type != tt.wantT {
					t.Errorf("ParseFeeModel() type = %v, want %v", got.Type, tt.wantT)
				}
				if got.Taker != tt.wantTkr {
					t.Errorf("ParseFeeModel() taker = %v, want %v", got.Taker, tt.wantTkr)
				}
			}
		})
	}
}

func TestNetPayout(t *testing.T) {
	tests := []struct {
		name  string
		model FeeModel
		want  *big.Rat
	}{
		{"none", FeeModel{Type: "none"}, big.NewRat(1, 1)},
		{"percentage 1%", FeeModel{Type: "percentage", Taker: 0.01}, big.NewRat(99, 100)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.model.NetPayout()
			if got.Cmp(tt.want) != 0 {
				t.Errorf("NetPayout() = %v, want %v", got, tt.want)
			}
		})
	}
}
