package notify

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Alert mirrors the alerts table row for formatting.
type Alert struct {
	ID        int64
	Kind      string // "arb"
	EventID   *int64
	Payload   AlertPayload
	NetEdge   string // decimal string
	CreatedAt time.Time
}

// AlertPayload is the structured content of an alert.
type AlertPayload struct {
	VenueA   string `json:"venue_a"`
	VenueB   string `json:"venue_b"`
	TitleA   string `json:"title_a"`
	TitleB   string `json:"title_b"`
	YesPrice string `json:"yes_price"`
	NoPrice  string `json:"no_price"`
	NetEdge  string `json:"net_edge"`
	ExecSize string `json:"exec_size"`
	LinkA    string `json:"link_a,omitempty"`
	LinkB    string `json:"link_b,omitempty"`
}

// FormatAlert returns the Telegram message text for an arb alert.
// Must be:
// - Terse and numeric
// - Screenshot-friendly (no markdown that breaks on screenshot)
// - Watermarked with "corridor.app"
// - Use HTML parse mode for Telegram
//
// Example output:
// 🔀 <b>ARB: Will BTC hit $100K by Dec 2026?</b>
//    Polymarket YES  @<code>0.42</code>  │  Kalshi NO  @<code>0.55</code>
//    Net edge: 3.0%  │  Size: ~$2,400
//    <i>corridor.app • 14:32 UTC</i>
func FormatAlert(a Alert) string {
	var sb strings.Builder

	// Title
	sb.WriteString(fmt.Sprintf("🔀 <b>ARB: %s</b>\n", a.Payload.TitleA))

	// Prices
	sb.WriteString(fmt.Sprintf("   %s YES  @<code>%s</code>  │  %s NO  @<code>%s</code>\n",
		a.Payload.VenueA, a.Payload.YesPrice,
		a.Payload.VenueB, a.Payload.NoPrice))

	// Stats
	edgePct := "0.0%"
	if val, err := strconv.ParseFloat(a.NetEdge, 64); err == nil {
		edgePct = fmt.Sprintf("%.1f%%", val*100)
	}

	formattedSize := formatMoney(a.Payload.ExecSize)

	sb.WriteString(fmt.Sprintf("   Net edge: %s  │  Size: ~%s\n", edgePct, formattedSize))

	// Watermark
	sb.WriteString(fmt.Sprintf("   <i>corridor.app • %s UTC</i>", a.CreatedAt.UTC().Format("15:04")))

	return sb.String()
}

// FormatAlertDelayed returns a watermarked, delayed version for the free channel.
// Adds "⏳ DELAYED" prefix and heavier watermark.
func FormatAlertDelayed(a Alert) string {
	base := FormatAlert(a)
	base = strings.Replace(base, "🔀 <b>ARB:", "⏳ <b>DELAYED ARB:", 1)
	base = strings.Replace(base, "corridor.app •", "corridor.app (Free Tier) •", 1)
	return base
}

func formatMoney(s string) string {
	val, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return "$" + s
	}
	intVal := int64(val)
	str := strconv.FormatInt(intVal, 10)
	var result strings.Builder
	result.WriteRune('$')
	for i, c := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			result.WriteRune(',')
		}
		result.WriteRune(c)
	}
	return result.String()
}
