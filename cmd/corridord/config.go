package main

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	dbURL    string
	redisURL string
	logLevel slog.Level
	port     string

	polymarketMetaEvery time.Duration
	kalshiMetaEvery     time.Duration
	quoteEvery          time.Duration
	resolveEvery        time.Duration

	quoteRetentionDays int

	polymarketGammaURL string
	polymarketClobURL  string
	kalshiBaseURL      string

	userAgentContact string

	// Parked features (docs/archive/PLAN.md): off unless explicitly enabled.
	spreadEnabled   bool
	telegramEnabled bool

	// Spread engine + Telegram alerts (parked)
	spreadEvery time.Duration
	notifyEvery time.Duration

	telegramBotToken   string
	telegramChannelID  string
	telegramProChatIDs []string
}

// loadConfig reads everything from the environment. No flags, no files:
// the container, the Makefile, and `make run` all configure the binary
// the same single way.
func loadConfig() (config, error) {
	c := config{
		dbURL:               os.Getenv("DB_URL"),
		redisURL:            envDefault("REDIS_URL", ""),
		port:                envDefault("PORT", "8080"),
		polymarketMetaEvery: envSeconds("POLYMARKET_POLL_INTERVAL_S", 60),
		kalshiMetaEvery:     envSeconds("KALSHI_POLL_INTERVAL_S", 60),
		quoteEvery:          envSeconds("QUOTE_POLL_INTERVAL_S", 10),
		// WHY off by default (0): its first pass records ~1,450 results, a bulk
		// UPDATE that needs approval (D19). Set e.g. 600 (10 min) to enable; each
		// sweep shares the venue's 1 req/s cap with the quote loop.
		resolveEvery: envSeconds("RESOLUTION_POLL_INTERVAL_S", 0),
		// WHY 36500 (~100 years): quote history is never deleted (prime
		// directive). The old 7-day default silently pruned the history the
		// agent is scored from; a missing env value must never bring it back.
		quoteRetentionDays: envInt("QUOTE_RETENTION_DAYS", 36500),
		polymarketGammaURL: envDefault("POLYMARKET_GAMMA_URL", "https://gamma-api.polymarket.com"),
		polymarketClobURL:  envDefault("POLYMARKET_CLOB_URL", "https://clob.polymarket.com"),
		// WHY external-api and not api.elections: Kalshi's docs put
		// keyless public market data on external-api.kalshi.com
		// ("public endpoints that don't require API keys");
		// api.elections.kalshi.com is the authenticated host that
		// expects key-signed requests — pointing an anonymous bot at it
		// fails every request and ingests nothing.
		kalshiBaseURL:    envDefault("KALSHI_BASE_URL", "https://external-api.kalshi.com/trade-api/v2"),
		userAgentContact: envDefault("USER_AGENT_CONTACT", "miraclesayscode@gmail.com"),

		// WHY off by default: spread + Telegram served the old arb-alert
		// product and now scan stale, dropped-scope matches. They are parked, not
		// deleted; turning them on must be a deliberate config change.
		spreadEnabled:   envBool("SPREAD_ENABLED", false),
		telegramEnabled: envBool("TELEGRAM_ENABLED", false),

		// Spread engine + Telegram alerts (parked).
		// WHY generous defaults: the spread engine is not time-critical at
		// Phase 3 launch — checking every 30s is fast enough for arbs that
		// typically persist for minutes. The notify loop checks for new
		// alerts every 5s so Pro users see them promptly.
		spreadEvery: envSeconds("SPREAD_POLL_INTERVAL_S", 30),
		notifyEvery: envSeconds("NOTIFY_POLL_INTERVAL_S", 5),

		telegramBotToken:   os.Getenv("TELEGRAM_BOT_TOKEN"),
		telegramChannelID:  envDefault("TELEGRAM_CHANNEL_ID", ""),
		telegramProChatIDs: envCSV("TELEGRAM_PRO_CHAT_IDS"),
	}
	if c.dbURL == "" {
		return c, fmt.Errorf("DB_URL is required")
	}
	switch envDefault("LOG_LEVEL", "info") {
	case "debug":
		c.logLevel = slog.LevelDebug
	case "warn":
		c.logLevel = slog.LevelWarn
	case "error":
		c.logLevel = slog.LevelError
	default:
		c.logLevel = slog.LevelInfo
	}
	return c, nil
}

func envDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// envBool accepts true/false/1/0 (strconv.ParseBool); anything else,
// including empty, falls back to def.
func envBool(key string, def bool) bool {
	b, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return def
	}
	return b
}

func envSeconds(key string, def int) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return time.Duration(def) * time.Second
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return time.Duration(def) * time.Second
	}
	return time.Duration(n) * time.Second
}

// envCSV parses a comma-separated env var into a string slice.
// Empty values and whitespace are trimmed. An empty var returns nil.
func envCSV(key string) []string {
	v := os.Getenv(key)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
