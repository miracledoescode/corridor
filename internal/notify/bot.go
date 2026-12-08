package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Bot is a minimal Telegram bot client using the Bot API over HTTP.
type Bot struct {
	token      string
	channelID  string   // public channel for free-tier broadcasts
	proChatIDs []string // whitelisted chat IDs for instant pro alerts
	apiBase    string   // https://api.telegram.org/bot<token>
	client     *http.Client
	log        *slog.Logger
}

func NewBot(token, channelID string, proChatIDs []string, log *slog.Logger) *Bot {
	return &Bot{
		token:      token,
		channelID:  channelID,
		proChatIDs: proChatIDs,
		apiBase:    "https://api.telegram.org/bot" + token,
		client:     &http.Client{Timeout: 10 * time.Second},
		log:        log,
	}
}

type sendMessageReq struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
}

// SendMessage sends a message to a specific chat ID.
// Returns nil on success, error on failure.
func (b *Bot) SendMessage(ctx context.Context, chatID, text string) error {
	if !b.Enabled() {
		return nil
	}

	reqBody := sendMessageReq{
		ChatID:    chatID,
		Text:      text,
		ParseMode: "HTML",
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/sendMessage", b.apiBase)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		b.log.Warn("telegram rate limited", "chat_id", chatID)
		return fmt.Errorf("rate limited (429)")
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	return nil
}

// BroadcastFreeChannel sends a delayed/watermarked alert to the public channel.
func (b *Bot) BroadcastFreeChannel(ctx context.Context, a Alert) error {
	text := FormatAlertDelayed(a)
	return b.SendMessage(ctx, b.channelID, text)
}

// NotifyPro sends instant alerts to all whitelisted pro chat IDs.
func (b *Bot) NotifyPro(ctx context.Context, a Alert) error {
	text := FormatAlert(a)
	for _, chatID := range b.proChatIDs {
		if err := b.SendMessage(ctx, chatID, text); err != nil {
			b.log.Error("failed to notify pro chat", "chat_id", chatID, "error", err)
			// Continue to notify others even if one fails
		}
	}
	return nil
}

// Enabled returns true if the bot has a token configured.
func (b *Bot) Enabled() bool { return b.token != "" }
