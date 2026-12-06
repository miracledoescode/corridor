package spread

import (
	"encoding/json"
	"fmt"
	"math/big"
)

// FeeModel represents a venue's fee structure, parsed from venues.fee_model JSONB.
type FeeModel struct {
	Type  string  `json:"type"`  // "none", "percentage", "flat"
	Taker float64 `json:"taker"` // NOT used for prices — only for fee calculation metadata
}

// ParseFeeModel parses the JSONB fee_model column.
func ParseFeeModel(raw []byte) (FeeModel, error) {
	if len(raw) == 0 {
		return FeeModel{Type: "none"}, nil
	}
	var f FeeModel
	if err := json.Unmarshal(raw, &f); err != nil {
		return FeeModel{}, fmt.Errorf("failed to unmarshal fee model: %w", err)
	}
	if f.Type == "" {
		f.Type = "none"
	}
	return f, nil
}

// NetPayout returns the net payout after fees for a winning position.
// If you buy at price p and win, gross payout is 1.00.
// Net = 1.00 - fee. For percentage: net = 1.00 - taker.
// For none: net = 1.00.
// WHY: We use math/big.Rat for exact arithmetic as per project rules (no float for prices).
func (f FeeModel) NetPayout() *big.Rat {
	one := big.NewRat(1, 1)
	if f.Type == "percentage" {
		// convert float64 to string first to avoid binary precision issues
		takerStr := fmt.Sprintf("%g", f.Taker)
		taker, _ := new(big.Rat).SetString(takerStr)
		return new(big.Rat).Sub(one, taker)
	}
	return one
}
