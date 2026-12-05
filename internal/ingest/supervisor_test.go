package ingest

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAdapter lets tests script venue behavior, including panics.
type fakeAdapter struct {
	slug       string
	fetchCalls atomic.Int64
	panicUntil int64         // FetchMarkets panics while fetchCalls <= panicUntil
	metaDelay  time.Duration // FetchMarkets blocks this long (simulates a slow metadata write)

	resolveCalls atomic.Int64
}

func (f *fakeAdapter) FetchMarkets(ctx context.Context) ([]Market, error) {
	n := f.fetchCalls.Add(1)
	if n <= f.panicUntil {
		panic("scripted venue panic")
	}
	if f.metaDelay > 0 {
		select {
		case <-time.After(f.metaDelay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []Market{{VenueMarketID: "m1", Title: "t", Status: "active", Raw: []byte(`{}`)}}, nil
}

func (f *fakeAdapter) FetchQuotes(ctx context.Context, ids []string) ([]Quote, error) {
	return []Quote{{VenueMarketID: "m1", VenueOutcomeID: "o1", Time: time.Now()}}, nil
}

func (f *fakeAdapter) FetchResolutions(ctx context.Context, ids []string) ([]Resolution, error) {
	f.resolveCalls.Add(1)
	out := make([]Resolution, len(ids))
	for i, id := range ids {
		out[i] = Resolution{VenueMarketID: id, VenueOutcomeID: "o1", ResolvedAt: time.Now()}
	}
	return out, nil
}

func (f *fakeAdapter) Health(ctx context.Context) error { return nil }
func (f *fakeAdapter) Slug() string                     { return f.slug }

// memSink counts writes per venue.
type memSink struct {
	mu       sync.Mutex
	markets  map[string]int
	quotes   map[string]int
	pending  []string // PendingResolutionIDs result
	resolved map[string]int
}

func (m *memSink) PendingResolutionIDs(ctx context.Context, slug string) ([]string, error) {
	return m.pending, nil
}

func (m *memSink) RecordResolutions(ctx context.Context, slug string, rs []Resolution) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resolved[slug] += len(rs)
	return len(rs), nil
}

func newMemSink() *memSink {
	return &memSink{markets: map[string]int{}, quotes: map[string]int{}, resolved: map[string]int{}}
}

// TestResolveLoop: the resolution loop records venue results for pending
// markets, and makes no venue request when nothing is pending.
func TestResolveLoop(t *testing.T) {
	for _, tt := range []struct {
		name      string
		pending   []string
		wantCalls bool
	}{
		{"pending markets", []string{"m1", "m2"}, true},
		{"nothing pending", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sink := newMemSink()
			sink.pending = tt.pending
			a := &fakeAdapter{slug: "v"}
			s := NewSupervisor(sink, slog.Default(), []VenueSpec{{
				Adapter: a, MetaEvery: time.Hour, QuoteEvery: time.Hour, ResolveEvery: 10 * time.Millisecond,
			}})
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
			defer cancel()
			s.Run(ctx)

			sink.mu.Lock()
			got := sink.resolved["v"]
			sink.mu.Unlock()
			if calls := a.resolveCalls.Load(); (calls > 0) != tt.wantCalls {
				t.Errorf("FetchResolutions calls = %d, want any: %v", calls, tt.wantCalls)
			}
			if tt.wantCalls && got < len(tt.pending) {
				t.Errorf("recorded %d resolutions, want >= %d", got, len(tt.pending))
			}
		})
	}
}

func (m *memSink) UpsertMarkets(ctx context.Context, slug string, ms []Market) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.markets[slug] += len(ms)
	return len(ms), nil
}

func (m *memSink) InsertQuotes(ctx context.Context, slug string, qs []Quote) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quotes[slug] += len(qs)
	return len(qs), nil
}

func (m *memSink) ActiveMarketIDs(ctx context.Context, slug string) ([]string, error) {
	return []string{"m1"}, nil
}

func (m *memSink) MarkVenuePolled(ctx context.Context, slug string) error { return nil }

func (m *memSink) quoteCount(slug string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.quotes[slug]
}

// TestVenueIsolation is the hard rule: one venue panicking must never
// stop another venue's ingestion.
func TestVenueIsolation(t *testing.T) {
	sink := newMemSink()
	bad := &fakeAdapter{slug: "badvenue", panicUntil: 3}
	good := &fakeAdapter{slug: "goodvenue"}

	s := NewSupervisor(sink, slog.Default(), []VenueSpec{
		{Adapter: bad, MetaEvery: 10 * time.Millisecond, QuoteEvery: 5 * time.Millisecond},
		{Adapter: good, MetaEvery: 10 * time.Millisecond, QuoteEvery: 5 * time.Millisecond},
	})
	s.backoffBase = time.Millisecond
	s.backoffMax = 5 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	s.Run(ctx)

	if got := sink.quoteCount("goodvenue"); got == 0 {
		t.Fatal("good venue ingested zero quotes while bad venue was panicking")
	}
	if bad.fetchCalls.Load() <= 3 {
		t.Fatalf("bad venue was never restarted after panics: %d calls", bad.fetchCalls.Load())
	}
	if got := sink.quoteCount("badvenue"); got == 0 {
		t.Fatal("bad venue never recovered after panics stopped")
	}

	st := s.Status()
	if st["badvenue"].Restarts < 3 {
		t.Errorf("expected >=3 recorded restarts for badvenue, got %d", st["badvenue"].Restarts)
	}
}

// TestMetaDoesNotBlockQuotes is the regression guard for the metadata-freeze
// bug: a slow metadata poll must not stall quote ingestion. FetchMarkets
// blocks for the entire test window; with the old single-goroutine loop that
// froze quotes (they ran in the same loop), so quoteCount would be ~0. With
// metadata and quotes on separate loops, quotes keep flowing.
func TestMetaDoesNotBlockQuotes(t *testing.T) {
	sink := newMemSink()
	slow := &fakeAdapter{slug: "slowmeta", metaDelay: time.Second}

	s := NewSupervisor(sink, slog.Default(), []VenueSpec{
		{Adapter: slow, MetaEvery: 10 * time.Millisecond, QuoteEvery: 5 * time.Millisecond},
	})
	s.backoffBase = time.Millisecond
	s.backoffMax = 5 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	s.Run(ctx)

	// ~40 quote ticks fit in 200ms while the metadata poll is blocked the
	// whole time. Require a healthy fraction of them to have landed.
	if got := sink.quoteCount("slowmeta"); got < 5 {
		t.Fatalf("quotes stalled behind a blocked metadata poll: only %d quotes in 200ms", got)
	}
}
