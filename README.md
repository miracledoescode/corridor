# Corridor

A Go daemon that captures every market and every price change on Polymarket and Kalshi into Postgres, tracks each market to resolution, and pairs equivalent markets across the two venues.

**Status: Paused Dec 2026.** I built Corridor as the data layer for a forecasting agent that would be scored against the market, and only trade if it showed an edge. I've decided not to trade prediction markets, so the agent (phases 2–5 of the plan) was cancelled before it was built. The data layer below works and ran against production. Nothing is running now and no new features are planned. The repo stays public as a case study.

---

## Architecture

```mermaid
flowchart LR
    subgraph venues[Venues, public APIs]
        PG[Polymarket<br/>Gamma + CLOB]
        KA[Kalshi<br/>keyless external-api host]
    end

    subgraph corridord[corridord: one Go binary]
        direction TB
        SUP[Supervisor<br/>restart with backoff]
        PM[polymarket: metadata loop]
        PQ[polymarket: quote loop]
        PR[polymarket: resolution loop]
        KM[kalshi: metadata loop]
        KQ[kalshi: quote loop]
        KR[kalshi: resolution loop]
        API[HTTP API<br/>/healthz]
        SUP --> PM & PQ & PR & KM & KQ & KR
    end

    PG --> PM & PQ & PR
    KA --> KM & KQ & KR

    PM & KM & PR & KR -->|idempotent upserts,<br/>raw JSONB| DB[(Supabase Postgres + pgvector<br/>via transaction pooler :6543)]
    PQ & KQ -->|price changes only| DB
    PQ & KQ -.->|optional| R[(Redis<br/>live top of book)]
    DB --> API

    subgraph match[match/: Python batch job]
        EMB[embeddings + cosine prefilter] --> LLM[Groq LLM confirms] --> DIFF[resolution-criteria diff] --> HR[human review CLI]
    end
    DB <--> match
```

Each venue has its own supervised metadata, quote and resolution loops. The matcher is a separate Python job that reads markets and writes `market_matches`.

---

## By the numbers

Read from the production DB on 2026-12-06 08:12 UTC, in one `BEGIN READ ONLY` transaction. These are exact counts, not estimates.

| What | Count |
|---|---|
| Markets tracked | **46,220** (Polymarket 45,581 · Kalshi 639) |
| Outcomes | 92,440 |
| Quote rows (price changes) | **111,589** |
| Resolutions recorded | **1,637** (Polymarket 1,615 · Kalshi 22) |
| Cross-venue matches, `EXACT` | **124**, all 124 human-reviewed |
| Cross-venue matches, `CHECK_TERMS` | 3 |
| Markets first seen | 2026-06-17 |
| Quote history | 2026-11-28 21:07 → 2026-12-06 08:11 UTC |
| Database size | 510 MB |

Quote history starts on 2026-11-28 because a 7-day retention prune was deleting older quotes until 2026-12-05. See [incidents](#incidents-and-lessons).

---

## Engineering decisions

**Venue isolation.** Each venue gets its own goroutines for metadata, quotes and resolutions, each under a supervisor that restarts it with backoff.
*Why:* one venue's outage, rate limit or slow write must never stop another venue, and a slow metadata write must never freeze price capture.

**Raw venue payloads kept in JSONB.** `markets.raw` stores the exact venue response next to the normalized columns.
*Why:* normalization can be re-run when a parser bug turns up, but history can't be re-fetched. (Quotes don't store raw. It was about 90% of quote bytes and nothing read it. See incidents.)

**Idempotent upserts everywhere.** Markets upsert on `(venue_id, venue_market_id)`. Quotes have a unique `(outcome_id, time)`. Resolutions only write markets that aren't resolved yet.
*Why:* every loop can crash and retry at any point. A re-run must be a no-op, never a duplicate.

**`NUMERIC` for prices and probabilities, never float.** Prices are `NUMERIC(8,5)` and parsed from venue strings straight into `pgtype.Numeric`.
*Why:* `0.1 + 0.2` problems in a dataset meant for scoring forecasts would quietly bias every result.

**Quotes are price changes, not samples.** A quote row is written only when an outcome's bid, ask or last price differs from its last stored row. Liveness is a separate per-venue heartbeat (`venues.last_polled_at`).
*Why:* this cut row growth 5–20×. Sampling every 10s would have filled the free-tier DB in days. The cost is that "price at time T" means "latest row at or before T", which is documented in RUNBOOK.md.

**pgx in simple-protocol mode behind the transaction pooler.** `DefaultQueryExecMode = QueryExecModeSimpleProtocol`, plus an `AfterConnect` hook that registers `[]byte` as `jsonb`.
*Why:* Supabase's transaction pooler doesn't pin a client to one backend, so server-side prepared statements vanish between round trips (`26000` errors). Simple protocol prepares nothing, so there's nothing to lose.

**Kalshi through the keyless public host.** `external-api.kalshi.com`, not the authenticated trading host, with an identified User-Agent and a `scopedSeries` allowlist.
*Why:* anonymous polls fail on the trading host, which caused the day-one outage. The allowlist exists because an unscoped sweep once took ingestion down (see below). An empty allowlist refuses to sweep at all.

**Matching: embeddings, then an LLM, then a human.** Sentence-transformer embeddings and a cosine prefilter find candidate pairs. A Groq-hosted LLM must confirm they're the same event, a resolution-criteria diff assigns `EXACT` / `CHECK_TERMS` / `RELATED`, and a human review CLI signs off.
*Why:* a false "same market" match is the most expensive error here, because it scores the agent against the wrong price. So each stage can only demote a pair, and nothing becomes `EXACT` from similarity alone.

---

## Incidents and lessons

**The 47-hour parlay crash.** An unscoped Kalshi sweep pulled 187K+ combinatorial parlay markets and crashed ingestion for about 47 hours.
*Lesson:* a sweep over an API you don't control needs an allowlist that fails closed. That's now `scopedSeries`, with a guardrail comment in `internal/ingest/kalshi/adapter.go`.

**Retention pruning.** In June 2026 the quotes table hit 508 MB in about a day, against a 500 MB free-tier cap. The fix was to stop storing quote raw payloads and add a daily prune of quotes older than 7 days. That kept the DB alive, but it quietly deleted the history a forecasting agent would need. On 2026-12-05 the default became 36,500 days (never), and the rule became: quote history is never deleted, and space is solved by dedupe, compaction or a bigger plan.
*Lesson:* a retention default is a product decision about what data is worth, not just an ops setting. Write down what it destroys.

**The read-only `SET` leak.** During a production check on 2026-12-05, a plain `SET default_transaction_read_only = on` went through Supabase's Supavisor pooler. The pooler handed that server connection to corridord, and every write failed as read-only for about 45 minutes. The fix was to reset it through both ports until every connection read `off`. Supervised loops then recovered on their own.
*Lesson:* behind a pooler, session state isn't yours. Production checks now use `BEGIN READ ONLY; …; COMMIT;` only, and this is a rule in RUNBOOK.md.

---

## Stack

Go 1.26 (chi, pgx, sqlc, slog, goose) · Python 3.12 (uv, pydantic, sentence-transformers, psycopg3) · Postgres + pgvector on Supabase · Redis · Docker Compose

---

## Running it

**Prerequisites:** Go 1.26+, Docker, `make`. The matcher also needs Python 3.12 and `uv`.

```bash
cp .env.example .env     # set DB_URL (Supabase pooler or local Postgres); GROQ_API_KEY for the matcher
make up                  # docker compose: corridord + redis
make migrate             # goose migrations
make run                 # corridord locally: ingest + API
make verify              # venue / market / quote counts and lag
make test                # Go tests; DB integration tests need TEST_DB_URL (see RUNBOOK.md)
```

Matcher:

```bash
cd match && uv sync
uv run python -m jobs.run_match          # embed → LLM confirm → write market_matches
uv run python -m matcher.review_queue    # human review CLI
```

Read [`RUNBOOK.md`](./RUNBOOK.md) before touching connection code or a production database.

---

## Project layout

```text
cmd/corridord/        single binary: config, supervisor wiring, retention, API server
internal/ingest/      venue adapter interface, supervisor, polymarket/, kalshi/
internal/store/       pgx store + sqlc-generated queries (gen/), integration tests
internal/api/         /healthz (per-venue lag and loop health)
internal/cache/       Redis top-of-book (optional; ingestion runs without it)
internal/spread/      cross-venue spread math (parked, off by default)
internal/notify/      Telegram alerts (parked, off by default)
migrations/           goose SQL, embedded into the binary
match/                Python matcher: embed, pair_llm, resolution_diff, review_queue
docs/                 progress log (decisions D1–D23), resolution notes, archive/
.github/              CI (gofmt, vet, race tests, Postgres integration, pytest)
RUNBOOK.md            ops rules and incident write-ups
```

---

## How it was built

I built Corridor solo, from June to December 2026, while learning Go and Postgres operations. I used AI coding assistants heavily: Claude for planning and Claude Code for much of the implementation and review. I set the goals, made the design and production calls, approved every change to the live database, and reviewed the code. Every non-obvious decision has a "WHY" in the commit message or code comment, and every decision is logged in [`docs/progress.md`](./docs/progress.md), including the mistakes.

---

## License

MIT. See [LICENSE](./LICENSE).
