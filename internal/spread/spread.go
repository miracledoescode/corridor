package spread

import (
	"log/slog"
	"math/big"
)

// SpreadResult is one detected spread (potential arb) between two venues.
type SpreadResult struct {
	MatchID        int64
	EventID        *int64
	VenueA         string
	VenueB         string
	TitleA         string
	TitleB         string
	YesPriceA      *big.Rat // price of YES on venue A
	NoPriceB       *big.Rat // price of NO on venue B
	GrossSpread    *big.Rat // 1.00 - (yes_A + no_B)
	NetSpread      *big.Rat // after fees
	ExecutableSize *big.Rat // MIN(liquidity_a, liquidity_b) in USD
	IsArb          bool     // NetSpread > 0
}

type MatchInput struct {
	MatchID int64
	EventID *int64
	SideA   SideInput
	SideB   SideInput
}

type SideInput struct {
	VenueSlug string
	Title     string
	FeeModel  FeeModel
	YesPrice  string
	NoPrice   string
	Liquidity string
}

// Calculator computes cross-venue spreads.
type Calculator struct {
	log *slog.Logger
}

// NewCalculator creates a new Calculator.
func NewCalculator(log *slog.Logger) *Calculator {
	return &Calculator{log: log}
}

// parseDecimal parses a decimal string to big.Rat.
// WHY: We use big.Rat for exact arithmetic as per project rules (no float for prices).
func parseDecimal(s string) (*big.Rat, bool) {
	if s == "" {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

// Compute takes a matched market pair, their latest quotes, and fee models,
// and returns SpreadResults for all arb-able outcome combinations.
//
// The standard prediction market arb:
//
//	Buy YES@VenueA at price pA → pays 1.00 if YES
//	Buy NO@VenueB  at price pB → pays 1.00 if NO
//	Total cost = pA + pB
//	If cost < 1.00 (net of fees), guaranteed profit = 1.00 - cost
//
// We check BOTH directions:
//
//	YES@A + NO@B and YES@B + NO@A
func (c *Calculator) Compute(match MatchInput) []SpreadResult {
	var results []SpreadResult

	// Parse prices
	yesA, okYesA := parseDecimal(match.SideA.YesPrice)
	noA, okNoA := parseDecimal(match.SideA.NoPrice)
	yesB, okYesB := parseDecimal(match.SideB.YesPrice)
	noB, okNoB := parseDecimal(match.SideB.NoPrice)

	liqA, okLiqA := parseDecimal(match.SideA.Liquidity)
	liqB, okLiqB := parseDecimal(match.SideB.Liquidity)

	one := big.NewRat(1, 1)

	var execSize *big.Rat
	if okLiqA && okLiqB {
		if liqA.Cmp(liqB) < 0 {
			execSize = liqA
		} else {
			execSize = liqB
		}
	} else if okLiqA {
		execSize = liqA
	} else if okLiqB {
		execSize = liqB
	} else {
		execSize = big.NewRat(0, 1)
	}

	netA := match.SideA.FeeModel.NetPayout()
	netB := match.SideB.FeeModel.NetPayout()

	// Helper to check direction
	checkDirection := func(yesPrice *big.Rat, noPrice *big.Rat, vA string, vB string, titleA string, titleB string, netYes *big.Rat, netNo *big.Rat) {
		cost := new(big.Rat).Add(yesPrice, noPrice)
		grossSpread := new(big.Rat).Sub(one, cost)

		minNet := new(big.Rat).Set(netYes)
		if netNo.Cmp(minNet) < 0 {
			minNet.Set(netNo)
		}

		netSpread := new(big.Rat).Sub(minNet, cost)
		isArb := netSpread.Sign() > 0

		if isArb {
			results = append(results, SpreadResult{
				MatchID:        match.MatchID,
				EventID:        match.EventID,
				VenueA:         vA,
				VenueB:         vB,
				TitleA:         titleA,
				TitleB:         titleB,
				YesPriceA:      yesPrice,
				NoPriceB:       noPrice,
				GrossSpread:    grossSpread,
				NetSpread:      netSpread,
				ExecutableSize: execSize,
				IsArb:          isArb,
			})
		}
	}

	// Direction 1: YES@A and NO@B
	if okYesA && okNoB {
		checkDirection(yesA, noB, match.SideA.VenueSlug, match.SideB.VenueSlug, match.SideA.Title, match.SideB.Title, netA, netB)
	}
	// Direction 2: YES@B and NO@A
	if okYesB && okNoA {
		checkDirection(yesB, noA, match.SideB.VenueSlug, match.SideA.VenueSlug, match.SideB.Title, match.SideA.Title, netB, netA)
	}

	return results
}
