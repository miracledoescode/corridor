package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/miracledoescode/corridor/internal/spread"
	"github.com/miracledoescode/corridor/internal/store/gen"
)

// ExactMatch represents a verified cross-venue market pair ready for spread calculation.
type ExactMatch struct {
	MatchID int64
	EventID *int64
	MarketA MatchSide
	MarketB MatchSide
}

type MatchSide struct {
	MarketID      int64
	VenueSlug     string
	VenueMarketID string
	Title         string
	Outcomes      []MatchOutcome
}

type MatchOutcome struct {
	OutcomeID      int64
	VenueOutcomeID string
	Label          string
}

type Alert struct {
	ID           int64
	Kind         string
	EventID      *int64
	Payload      json.RawMessage
	NetEdge      pgtype.Numeric
	DispatchedAt *time.Time
	CreatedAt    time.Time
}

type EventResult struct {
	ID             int64
	CanonicalTitle string
	Category       *string
}

// ExactMatchesForSpreads fetches all verified matches and groups their outcomes.
// WHY GROUP IN GO: sqlc doesn't support nested arrays well, so we fetch the cartesian
// product and assemble it here to avoid n+1 queries.
func (s *Store) ExactMatchesForSpreads(ctx context.Context) ([]ExactMatch, error) {
	rows, err := s.q.ExactMatchesForSpreads(ctx)
	if err != nil {
		return nil, fmt.Errorf("query exact matches: %w", err)
	}

	matchesMap := make(map[int64]*ExactMatch)

	for _, r := range rows {
		if _, ok := matchesMap[r.MatchID]; !ok {
			var evID *int64
			if r.EventID.Valid {
				v := r.EventID.Int64
				evID = &v
			}
			matchesMap[r.MatchID] = &ExactMatch{
				MatchID: r.MatchID,
				EventID: evID,
				MarketA: MatchSide{
					MarketID:      r.AMarketID,
					VenueSlug:     r.AVenueSlug,
					VenueMarketID: r.AVenueMarketID,
					Title:         r.ATitle,
					Outcomes:      []MatchOutcome{},
				},
				MarketB: MatchSide{
					MarketID:      r.BMarketID,
					VenueSlug:     r.BVenueSlug,
					VenueMarketID: r.BVenueMarketID,
					Title:         r.BTitle,
					Outcomes:      []MatchOutcome{},
				},
			}
		}

		match := matchesMap[r.MatchID]

		// Add outcome A if not already present
		foundA := false
		for _, o := range match.MarketA.Outcomes {
			if o.OutcomeID == r.AOutcomeID {
				foundA = true
				break
			}
		}
		if !foundA {
			match.MarketA.Outcomes = append(match.MarketA.Outcomes, MatchOutcome{
				OutcomeID:      r.AOutcomeID,
				VenueOutcomeID: r.AVenueOutcomeID,
				Label:          r.ALabel,
			})
		}

		// Add outcome B if not already present
		foundB := false
		for _, o := range match.MarketB.Outcomes {
			if o.OutcomeID == r.BOutcomeID {
				foundB = true
				break
			}
		}
		if !foundB {
			match.MarketB.Outcomes = append(match.MarketB.Outcomes, MatchOutcome{
				OutcomeID:      r.BOutcomeID,
				VenueOutcomeID: r.BVenueOutcomeID,
				Label:          r.BLabel,
			})
		}
	}

	var results []ExactMatch
	for _, m := range matchesMap {
		results = append(results, *m)
	}

	return results, nil
}

func (s *Store) InsertAlert(ctx context.Context, kind string, eventID *int64, payload []byte, netEdge pgtype.Numeric) (int64, error) {
	var evID pgtype.Int8
	if eventID != nil {
		evID.Int64 = *eventID
		evID.Valid = true
	}
	id, err := s.q.InsertAlert(ctx, gen.InsertAlertParams{
		Kind:    kind,
		EventID: evID,
		Payload: payload,
		NetEdge: netEdge,
	})
	if err != nil {
		return 0, fmt.Errorf("insert alert: %w", err)
	}
	return id, nil
}

func (s *Store) UndispatchedAlerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.q.UndispatchedAlerts(ctx)
	if err != nil {
		return nil, fmt.Errorf("undispatched alerts: %w", err)
	}

	var alerts []Alert
	for _, r := range rows {
		var dispatchedAt *time.Time
		if r.DispatchedAt.Valid {
			dispatchedAt = &r.DispatchedAt.Time
		}
		var evID *int64
		if r.EventID.Valid {
			v := r.EventID.Int64
			evID = &v
		}
		alerts = append(alerts, Alert{
			ID:           r.ID,
			Kind:         r.Kind,
			EventID:      evID,
			Payload:      json.RawMessage(r.Payload),
			NetEdge:      r.NetEdge,
			DispatchedAt: dispatchedAt,
			CreatedAt:    r.CreatedAt.Time,
		})
	}
	return alerts, nil
}

func (s *Store) MarkAlertDispatched(ctx context.Context, id int64) error {
	if err := s.q.MarkDispatched(ctx, id); err != nil {
		return fmt.Errorf("mark alert dispatched: %w", err)
	}
	return nil
}

func (s *Store) UpsertFXRate(ctx context.Context, pair, source string, rate pgtype.Numeric, t time.Time) error {
	var pgt pgtype.Timestamptz
	pgt.Time = t
	pgt.Valid = true

	if err := s.q.UpsertFXRate(ctx, gen.UpsertFXRateParams{
		Time:   pgt,
		Pair:   pair,
		Rate:   rate,
		Source: source,
	}); err != nil {
		return fmt.Errorf("upsert fx rate: %w", err)
	}
	return nil
}

func (s *Store) LatestFXRate(ctx context.Context, pair string) (pgtype.Numeric, error) {
	rate, err := s.q.LatestFXRate(ctx, pair)
	if err != nil {
		return pgtype.Numeric{}, fmt.Errorf("latest fx rate: %w", err)
	}
	return rate, nil
}

func (s *Store) SearchEvents(ctx context.Context, query string) ([]EventResult, error) {
	var pgt pgtype.Text
	pgt.String = query
	pgt.Valid = true
	rows, err := s.q.SearchEvents(ctx, pgt)
	if err != nil {
		return nil, fmt.Errorf("search events: %w", err)
	}

	var results []EventResult
	for _, r := range rows {
		var cat *string
		if r.Category.Valid {
			cat = &r.Category.String
		}
		results = append(results, EventResult{
			ID:             r.ID,
			CanonicalTitle: r.CanonicalTitle,
			Category:       cat,
		})
	}
	return results, nil
}

// VenueFeeModel returns the parsed fee model for a venue. Uses a raw query
// because fee_model is only needed by the spread engine, not worth a
// dedicated sqlc query yet.
func (s *Store) VenueFeeModel(ctx context.Context, venueSlug string) (spread.FeeModel, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT fee_model FROM venues WHERE slug = $1`, venueSlug).Scan(&raw)
	if err != nil {
		return spread.FeeModel{Type: "none"}, fmt.Errorf("venue fee model: %w", err)
	}
	return spread.ParseFeeModel(raw)
}

