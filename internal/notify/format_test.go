package notify

import (
	"testing"
	"time"
)

func TestFormatAlert(t *testing.T) {
	ts := time.Date(2026, 9, 12, 14, 32, 0, 0, time.UTC)

	tests := []struct {
		name    string
		alert   Alert
		delayed bool
		want    string
	}{
		{
			name: "standard arb",
			alert: Alert{
				ID:   1,
				Kind: "arb",
				Payload: AlertPayload{
					VenueA:   "Polymarket",
					VenueB:   "Kalshi",
					TitleA:   "Will BTC hit $100K by Dec 2026?",
					TitleB:   "Will BTC hit $100K by Dec 2026?",
					YesPrice: "0.42",
					NoPrice:  "0.55",
					NetEdge:  "0.03",
					ExecSize: "2400",
					LinkA:    "https://poly",
					LinkB:    "https://kalshi",
				},
				NetEdge:   "0.03",
				CreatedAt: ts,
			},
			delayed: false,
			want: "🔀 <b>ARB: Will BTC hit $100K by Dec 2026?</b>\n" +
				"   Polymarket YES  @<code>0.42</code>  │  Kalshi NO  @<code>0.55</code>\n" +
				"   Net edge: 3.0%  │  Size: ~$2,400\n" +
				"   <i>corridor.app • 14:32 UTC</i>",
		},
		{
			name: "delayed arb",
			alert: Alert{
				ID:   2,
				Kind: "arb",
				Payload: AlertPayload{
					VenueA:   "Polymarket",
					VenueB:   "Kalshi",
					TitleA:   "Will BTC hit $100K by Dec 2026?",
					YesPrice: "0.42",
					NoPrice:  "0.55",
					NetEdge:  "0.03",
					ExecSize: "2400",
				},
				NetEdge:   "0.03",
				CreatedAt: ts,
			},
			delayed: true,
			want: "⏳ <b>DELAYED ARB: Will BTC hit $100K by Dec 2026?</b>\n" +
				"   Polymarket YES  @<code>0.42</code>  │  Kalshi NO  @<code>0.55</code>\n" +
				"   Net edge: 3.0%  │  Size: ~$2,400\n" +
				"   <i>corridor.app (Free Tier) • 14:32 UTC</i>",
		},
		{
			name: "missing optional fields handled gracefully",
			alert: Alert{
				ID:   3,
				Kind: "arb",
				Payload: AlertPayload{
					VenueA:   "Polymarket",
					VenueB:   "Kalshi",
					TitleA:   "Missing links test",
					YesPrice: "0.50",
					NoPrice:  "0.50",
					NetEdge:  "0.00",
					ExecSize: "100",
				},
				NetEdge:   "0.00",
				CreatedAt: ts,
			},
			delayed: false,
			want: "🔀 <b>ARB: Missing links test</b>\n" +
				"   Polymarket YES  @<code>0.50</code>  │  Kalshi NO  @<code>0.50</code>\n" +
				"   Net edge: 0.0%  │  Size: ~$100\n" +
				"   <i>corridor.app • 14:32 UTC</i>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			if tt.delayed {
				got = FormatAlertDelayed(tt.alert)
			} else {
				got = FormatAlert(tt.alert)
			}
			if got != tt.want {
				t.Errorf("FormatAlert() mismatch:\nGot:\n%s\nWant:\n%s", got, tt.want)
			}
		})
	}
}
