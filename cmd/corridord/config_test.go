package main

import (
	"testing"
	"time"
)

// Regression test for the day-one Kalshi outage: the default base URL
// pointed at api.elections.kalshi.com, which is Kalshi's AUTHENTICATED
// host — every anonymous market-data request failed and the venue
// ingested nothing. Keyless public market data lives on
// external-api.kalshi.com; this pins the default so a future "tidy-up"
// can't silently point the bot back at an authenticated host.
func TestKalshiDefaultIsKeylessPublicHost(t *testing.T) {
	t.Setenv("DB_URL", "postgres://example/corridor")
	t.Setenv("KALSHI_BASE_URL", "")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := "https://external-api.kalshi.com/trade-api/v2"
	if cfg.kalshiBaseURL != want {
		t.Errorf("kalshiBaseURL default = %q, want %q (keyless public host)", cfg.kalshiBaseURL, want)
	}
}

// Regression test for the set-but-empty incident: `KALSHI_BASE_URL=`
// (no value) in .env reaches the process as an empty string, and an
// empty override must mean UNSET — fall back to the default keyless
// host, never call an empty URL or mask the compiled default.
func TestEmptyEnvFallsBackToDefault(t *testing.T) {
	t.Setenv("DB_URL", "postgres://example/corridor")
	for _, key := range []string{
		"KALSHI_BASE_URL", "POLYMARKET_GAMMA_URL", "POLYMARKET_CLOB_URL", "USER_AGENT_CONTACT",
	} {
		t.Setenv(key, "")
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.kalshiBaseURL != "https://external-api.kalshi.com/trade-api/v2" {
		t.Errorf("empty KALSHI_BASE_URL did not fall back: %q", cfg.kalshiBaseURL)
	}
	if cfg.polymarketGammaURL != "https://gamma-api.polymarket.com" {
		t.Errorf("empty POLYMARKET_GAMMA_URL did not fall back: %q", cfg.polymarketGammaURL)
	}
	if cfg.polymarketClobURL != "https://clob.polymarket.com" {
		t.Errorf("empty POLYMARKET_CLOB_URL did not fall back: %q", cfg.polymarketClobURL)
	}
	if cfg.userAgentContact == "" {
		t.Error("empty USER_AGENT_CONTACT did not fall back")
	}
}

func TestEnvOverridesKalshiHost(t *testing.T) {
	t.Setenv("DB_URL", "postgres://example/corridor")
	t.Setenv("KALSHI_BASE_URL", "http://localhost:9101/kalshi")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.kalshiBaseURL != "http://localhost:9101/kalshi" {
		t.Errorf("override not honored: %q", cfg.kalshiBaseURL)
	}
}

// The resolution loop stays off until enabled: its first pass is a bulk
// UPDATE that needs approval (D19).
func TestResolutionLoopOffByDefault(t *testing.T) {
	t.Setenv("DB_URL", "postgres://example/corridor")
	for env, want := range map[string]time.Duration{"": 0, "0": 0, "-5": 0, "600": 600 * time.Second} {
		t.Setenv("RESOLUTION_POLL_INTERVAL_S", env)
		cfg, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.resolveEvery != want {
			t.Errorf("RESOLUTION_POLL_INTERVAL_S=%q → %v, want %v", env, cfg.resolveEvery, want)
		}
	}
}

// Parked features must stay off unless deliberately enabled, and quote
// history must never be pruned by default (docs/archive/PLAN.md, prime directive).
func TestParkedFeatureAndRetentionDefaults(t *testing.T) {
	tests := []struct {
		name          string
		env           map[string]string
		wantSpread    bool
		wantTelegram  bool
		wantRetention int
	}{
		{"unset", map[string]string{}, false, false, 36500},
		{"empty", map[string]string{"SPREAD_ENABLED": "", "TELEGRAM_ENABLED": "", "QUOTE_RETENTION_DAYS": ""}, false, false, 36500},
		{"garbage", map[string]string{"SPREAD_ENABLED": "yes please", "TELEGRAM_ENABLED": "on", "QUOTE_RETENTION_DAYS": "-1"}, false, false, 36500},
		{"enabled", map[string]string{"SPREAD_ENABLED": "true", "TELEGRAM_ENABLED": "1", "QUOTE_RETENTION_DAYS": "400"}, true, true, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DB_URL", "postgres://example/corridor")
			for _, k := range []string{"SPREAD_ENABLED", "TELEGRAM_ENABLED", "QUOTE_RETENTION_DAYS"} {
				t.Setenv(k, tt.env[k])
			}
			cfg, err := loadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.spreadEnabled != tt.wantSpread {
				t.Errorf("spreadEnabled = %v, want %v", cfg.spreadEnabled, tt.wantSpread)
			}
			if cfg.telegramEnabled != tt.wantTelegram {
				t.Errorf("telegramEnabled = %v, want %v", cfg.telegramEnabled, tt.wantTelegram)
			}
			if cfg.quoteRetentionDays != tt.wantRetention {
				t.Errorf("quoteRetentionDays = %d, want %d", cfg.quoteRetentionDays, tt.wantRetention)
			}
		})
	}
}
