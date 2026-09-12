package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// AlertStore is the interface the dispatcher needs from the store layer.
type AlertStore interface {
	UndispatchedAlerts(ctx context.Context) ([]RawAlert, error)
	MarkAlertDispatched(ctx context.Context, id int64) error
}

// RawAlert is what comes from the DB — payload is raw JSON.
type RawAlert struct {
	ID        int64
	Kind      string
	EventID   *int64
	Payload   []byte // raw JSONB
	NetEdge   string // numeric as string
	CreatedAt time.Time
}

// Dispatcher polls for undispatched alerts and sends them via the bot.
type Dispatcher struct {
	store AlertStore
	bot   *Bot
	log   *slog.Logger
	every time.Duration
}

func NewDispatcher(store AlertStore, bot *Bot, log *slog.Logger, every time.Duration) *Dispatcher {
	return &Dispatcher{
		store: store,
		bot:   bot,
		log:   log,
		every: every,
	}
}

// Run polls for undispatched alerts on the configured interval.
// For each alert:
//   1. Mark dispatched_at = now() FIRST (before sending)
//   2. Send to pro users (instant, undelayed)
//   3. Queue for free channel (delayed, watermarked)
//
// WHY mark before send: if sending fails, we lose one alert rather than
// double-sending on retry. Missing one alert is acceptable; spamming
// users is not. And the alert is still in the DB for manual inspection.
//
// The free channel gets a delayed batch — accumulate alerts and send
// 2-3 per day. For MVP, just delay by 15 minutes.
func (d *Dispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(d.every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := d.dispatchOnce(ctx); err != nil {
				d.log.Error("dispatch cycle failed", "error", err)
				// Never crash - alert dispatch failures must not affect ingestion
			}
		}
	}
}

func (d *Dispatcher) dispatchOnce(ctx context.Context) error {
	alerts, err := d.store.UndispatchedAlerts(ctx)
	if err != nil {
		return fmt.Errorf("fetching undispatched alerts: %w", err)
	}

	for _, raw := range alerts {
		// 1. Mark dispatched FIRST
		// WHY: Missing one alert is acceptable; spamming users is not.
		if err := d.store.MarkAlertDispatched(ctx, raw.ID); err != nil {
			d.log.Error("failed to mark alert dispatched", "alert_id", raw.ID, "error", err)
			continue
		}

		// 2. Parse payload
		var payload AlertPayload
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			d.log.Error("failed to unmarshal alert payload", "alert_id", raw.ID, "error", err)
			continue
		}

		alert := Alert{
			ID:        raw.ID,
			Kind:      raw.Kind,
			EventID:   raw.EventID,
			Payload:   payload,
			NetEdge:   raw.NetEdge,
			CreatedAt: raw.CreatedAt,
		}

		// 3. Send to pro users
		if err := d.bot.NotifyPro(ctx, alert); err != nil {
			d.log.Error("failed to notify pro users", "alert_id", alert.ID, "error", err)
		}

		// 4. Queue for free channel
		// TODO: Implement delayed batching for the free channel. Skip for MVP.
	}

	return nil
}
