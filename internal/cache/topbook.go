// Package cache mirrors live top-of-book to Redis.
//
// WHY best-effort only: Postgres is the moat; Redis is a convenience for
// the future spread engine. A Redis outage must cost us nothing but a log
// line — never a quote.
package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const ttl = 60 * time.Second

// Entry is the live top-of-book for one outcome. Prices stay strings —
// the never-float rule applies to the cache too.
type Entry struct {
	Bid  string    `json:"bid,omitempty"`
	Ask  string    `json:"ask,omitempty"`
	Last string    `json:"last,omitempty"`
	Time time.Time `json:"time"`
}

type TopBook struct {
	rdb *redis.Client
	log *slog.Logger
}

func New(redisURL string, log *slog.Logger) (*TopBook, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	return &TopBook{rdb: redis.NewClient(opt), log: log}, nil
}

// Key builds a Redis key for a top-of-book entry. Exported so spread engine
// can batch keys without importing fmt strings.
func Key(venue, marketID, outcomeID string) string {
	return fmt.Sprintf("tob:%s:%s:%s", venue, marketID, outcomeID)
}

// Set writes one entry with a TTL. Failures are logged, never returned:
// callers on the ingest path must not branch on cache health.
func (t *TopBook) Set(ctx context.Context, venue, marketID, outcomeID string, e Entry) {
	b, err := json.Marshal(e)
	if err != nil {
		t.log.Warn("topbook marshal failed", "err", err)
		return
	}
	key := Key(venue, marketID, outcomeID)
	if err := t.rdb.Set(ctx, key, b, ttl).Err(); err != nil {
		t.log.Warn("topbook set failed", "key", key, "err", err)
	}
}

// Get reads one entry. Returns false if not found or on error (best-effort).
func (t *TopBook) Get(ctx context.Context, venue, marketID, outcomeID string) (Entry, bool) {
	key := Key(venue, marketID, outcomeID)
	b, err := t.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if err != redis.Nil {
			t.log.Warn("topbook get failed", "key", key, "err", err)
		}
		return Entry{}, false
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil {
		t.log.Warn("topbook unmarshal failed", "key", key, "err", err)
		return Entry{}, false
	}
	return e, true
}

// MGet reads multiple keys. Missing or unparseable keys are silently omitted.
func (t *TopBook) MGet(ctx context.Context, keys []string) map[string]Entry {
	if len(keys) == 0 {
		return nil
	}
	
	vals, err := t.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		t.log.Warn("topbook mget failed", "err", err)
		return nil
	}
	
	res := make(map[string]Entry)
	for i, v := range vals {
		if v == nil {
			continue // key not found
		}
		str, ok := v.(string)
		if !ok {
			t.log.Warn("topbook mget invalid type", "key", keys[i])
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(str), &e); err != nil {
			t.log.Warn("topbook mget unmarshal failed", "key", keys[i], "err", err)
			continue
		}
		res[keys[i]] = e
	}
	return res
}

func (t *TopBook) Close() error { return t.rdb.Close() }
