# Corridor

A personal prediction-market agent: a data layer that captures every market and quote across Polymarket and Kalshi, plus a forecasting agent that is scored against the market price.

The goal is evidence, not hope: the agent only ever touches real money if it beats the market net of fees over enough resolved markets. Until then everything is paper. See [`docs/PLAN.md`](./docs/PLAN.md).

---

## What it does

Corridor ingests live top-of-book quotes from Polymarket and Kalshi, keeps every price change forever, tracks each market from open to closed to resolved, and pairs equivalent markets across venues. That history is what the forecasting agent is scored against.

No custody. No order placement. Paper only.

---

## Status

Phases from [`docs/PLAN.md`](./docs/PLAN.md):

| Phase | Goal | Status |
|---|---|---|
| 0 — Re-point | Repo and docs describe only this goal; spread + Telegram parked; quote retention off | ✅ done |
| 1 — Trustworthy data | Every quote kept; every market's lifecycle and resolution known; DB under its limit | 🔨 in progress |
| 2 — Crypto coverage | BTC/ETH price-level markets on both venues, paired by a structured parser | 📅 planned |
| 3 — Forecast loop | Agent forecasts daily, scored against the market (Brier, paper P&L) | 📅 planned |
| 4 — Edge search | Money gate: does the agent beat the market anywhere? | 📅 planned |
| 5 — Small live trading | Only if the gate passes | ⛔ gated |

---

## What's built

- **Ingestion spine:** Live ingestion from Polymarket (~10,000 markets) and Kalshi (~130 active markets across crypto, US politics, sports, and macro). ~4s lag. Supervised goroutine-per-venue with backoff restarts — one venue failing never affects another.
- **Value-deduplication:** Quotes are written only on price change, not on every poll. 5–20x storage reduction vs. fixed-interval sampling.
- **Separate metadata and quote loops:** A slow metadata write can never freeze price capture. Each venue runs two independent supervised goroutines.
- **Row-level security:** RLS policies on all core tables.
- **Kalshi scoping guardrail:** An unscoped sweep once pulled 187K combinatorial parlay markets and crashed ingestion for ~47 hours. The fix is a `scopedSeries` allowlist in `internal/ingest/kalshi/adapter.go` — an empty allowlist refuses to sweep entirely. If you add venue coverage, respect this pattern.
- **Matching pipeline (in progress):** `match/` — sentence-transformers embeddings → cosine prefilter → Groq LLM confirmation → resolution-criteria diffing → `EXACT / CHECK_TERMS / RELATED` confidence tiers → human review CLI.

---

## The matcher's safety property

When uncertain, always demote. Never auto-promote to `EXACT`.

A false "these are the same market" match is the single biggest trust risk in this kind of product — it would score the agent against the wrong price, or advertise a fake arbitrage. The design enforces this at every step: the LLM must affirmatively confirm, the resolution diff must agree, and a human reviews before anything reaches `EXACT`. If you extend the matcher, keep this property.

---

## Getting started

**Prerequisites:** Go 1.26+, Python 3.12+, Docker, `make`, `uv`

```bash
git clone https://github.com/miracledoescode/corridor
cd corridor
cp .env.example .env          # fill in DB_URL (Supabase or local Postgres) + GROQ_API_KEY
make up                       # redis sidecar
make migrate                  # run goose migrations
make run                      # start corridord (ingest + api)
make verify                   # print venue/market/quote counts
```

To run the matching pipeline:

```bash
cd match
uv sync
uv run python -m jobs.run_match      # embed → LLM confirm → write market_matches
uv run python -m matcher.review_queue  # human review CLI (y/n/s/q)
```

---

## Project structure

```text
corridor/
├── cmd/corridord/main.go      # single binary: ingest + api
├── internal/
│   ├── ingest/                # venue adapters + supervised polling
│   │   ├── adapter.go         # interface: FetchMarkets / FetchQuotes / Health
│   │   ├── supervisor.go      # goroutine-per-venue, backoff restarts
│   │   ├── polymarket/
│   │   └── kalshi/
│   ├── store/                 # pgx + sqlc-generated queries
│   ├── spread/                # cross-venue spread math (parked, SPREAD_ENABLED=false)
│   ├── notify/                # telegram dispatch (parked, TELEGRAM_ENABLED=false)
│   └── api/                   # /healthz, /v1/events, /v1/quotes
├── match/                     # Python matching engine (batch jobs)
│   ├── pyproject.toml         # uv project
│   ├── matcher/
│   │   ├── db.py              # shared psycopg3 + pgvector connection
│   │   ├── embed.py           # sentence-transformers → markets.embedding
│   │   ├── pair_llm.py        # cosine prefilter → Groq LLM confirms same event
│   │   ├── resolution_diff.py # resolution criteria diff → confidence tier
│   │   └── review_queue.py    # human review CLI
│   └── jobs/run_match.py      # cron entrypoint (idempotent)
├── migrations/                # goose SQL files
├── ops/                       # deploy.sh, backup.sh, Caddyfile
└── web/                       # static frontend placeholder
```

---

## Architecture

Modular monolith. One binary, one database, venue isolation via goroutines.

```
ingest/  → Go     — venue adapters, supervised polling, raw JSONB storage
match/   → Python — LLM-powered event matching (batch jobs)
spread/  → Go     — fee-adjusted spread engine (parked)
notify/  → Go     — Telegram alerts (parked)
agent/   → Python — forecasting agent (Phase 3, not yet built)
```

**Stack:** Go 1.26 · Python 3.12 · PostgreSQL + pgvector · Redis · Docker

**Design principles:**
- Raw venue payloads stored in JSONB — normalization is re-runnable, history is not
- `NUMERIC` for all prices — never `float`
- One goroutine per venue — one venue failing never affects another
- Idempotent upserts everywhere
- Quote history is never deleted — space is managed by dedupe/compaction or a plan upgrade
- Crypto price markets pair by a structured parser; embeddings alone never produce `EXACT`

---

## Venues

| Venue | Region | API | Status |
|---|---|---|---|
| Polymarket | Global | Public (Gamma + CLOB) | ✅ live |
| Kalshi | US | Public REST | ✅ live |

**Kalshi series in scope:** crypto (BTC), US politics (SCOTUS, debt ceiling, stock trading ban), sports (NBA, NFL, F1, EPL), macro (Fed), space (Starship). See `scopedSeries` in `internal/ingest/kalshi/adapter.go` to add more — but read the guardrail comment first.

---

## If you want to extend this

The ingestion spine plus an EXACT-match event graph accruing over time is the core asset. Both require always-on infrastructure — a laptop that sleeps doesn't count. Get it on a real host before investing in anything else.

The matcher's safety property (demote when unsure) is the one design decision worth protecting above all others. Everything else is negotiable.

See [`RUNBOOK.md`](./RUNBOOK.md) for the Supabase pooler gotcha, Kalshi host history, and on-call notes. Read it before touching connection code.

---

## License

MIT
