> **Superseded: paused 2026-12-05.** Corridor is paused (see docs/progress.md D21–D23 and README.md). Kept for history; do not act on this plan.

# Handoff — Phase 0 (re-point) + Phase 1 (trustworthy data)

_Written 2026-12-05 from claude.ai planning. Scope ends at Phase 1: stop for
Miracle's review before any Phase 2 (crypto) or Phase 3 (agent) work._

## Goal
Finish re-pointing the repo at the new goal, then make the data layer
trustworthy: every quote kept, every market's lifecycle and resolution known,
DB under its size limit.

**Read first:** CLAUDE.md → docs/PLAN.md (goal, phases, decisions) → RUNBOOK.md.

## What changed (copy into docs/progress.md as D1–D11)
- D1 Goal: own forecasting/trading agent; money only if it proves an edge. Paper only.
- D2 Nigeria/Bayse/NGN FX dropped (docs edited, internal/spread/fx.go deleted).
- D3 World Cup dropped as focus; focus = crypto price levels (BTC/ETH). KXCLUBWC removed from Kalshi scopedSeries.
- D4 Spread engine + Telegram parked: SPREAD_ENABLED / TELEGRAM_ENABLED, default false.
- D5 Polymarket ingestion stays broad (top by 24h volume, all categories).
- D6 Crypto matching via structured parser; embeddings never make EXACT.
- D7 Paper only until the Phase 4 money gate.
- D8 Quote history is never deleted; QUOTE_RETENTION_DAYS default 7 → 36500.
- D9 This handoff covers Phase 0 + 1 only.
- D10 Prod DB: read-only queries OK; migrations, bulk updates, VACUUM → stop and ask.
- D11 corridord runs on a server/cloud host; host env changes are Miracle's.

## State of play
**Done in the working tree, uncommitted (verify, then commit):**
docs edits (Nigeria, World Cup, PLAN.md, CLAUDE.md/AGENTS.md rewrite), fx.go
deleted (staged), KXCLUBWC removed, cmd/corridord/{config,main,config_test}.go
(flags + retention default + table test, gofmt'd, NOT compiled yet), .env.example.
**Not done:** README/RUNBOOK/DESIGN cleanup; all of Phase 1.
**Blocking (Miracle):** the server still runs the 7-day prune until its env/code changes.

Baseline, measured on the live DB 2026-12-05 00:17 UTC:
- DB 533 MB (558,869,651 bytes). Free tier is 500 MB.
- markets 434 MB = heap 70 MB + TOAST 359 MB + indexes ~5 MB. Live raw JSON
  ~174 MB + resolution_criteria ~43 MB compressed, so ~140 MB of the TOAST is
  likely dead chunks from rewriting `raw` every metadata loop (verify).
- markets: 45,939 live tuples, 6,610 dead; 42,940 `active` with close_time in
  the past; 0 rows with any other status.
- quotes: earliest 2026-11-28 21:07:18 UTC (older history already pruned).
- market_matches: 124 EXACT (all World Cup; kept as history).

## Work queue (in order)
0. **Stale docs.** `git mv DESIGN.md docs/archive/DESIGN-saas-2026-09.md`; rewrite
   README intro + status table to PLAN.md phases, drop retention/free-tier-SaaS
   wording; RUNBOOK: replace retention guidance with "space is managed without
   deleting quotes". Check: `git grep -n -i -E "nigeria|bayse|ngn|world ?cup|KXCLUBWC|google flights" -- . ':!docs/'` returns nothing.
1. **Verify Phase 0 code.** `go build ./... && go test ./...` green, including
   TestParkedFeatureAndRetentionDefaults. Commit in pieces: Nigeria removal,
   World Cup removal, parked flags + retention default, docs. Check: running
   corridord locally logs `spread engine disabled` and `retention_days=36500`.
2. **Stop markets churn.** Propose first (Plan subagent). Upsert must not
   rewrite unchanged rows (compare a content hash or `IS DISTINCT FROM` on
   raw/criteria/title/close_time/status); decide how `last_seen` is tracked
   without rewriting the TOASTed row. Test: second identical metadata pass
   updates 0 market rows. Check on prod after deploy: `n_tup_upd` on markets
   grows ~0 per loop for unchanged markets.
3. **Closed lifecycle.** Mark markets `closed` when past close_time or absent
   from the venue's open list; adapters must stop hard-coding `active` for
   everything they've ever seen. Table-driven tests per venue. The backfill of
   the 42,940 rows is a bulk UPDATE → write the SQL, then stop and ask.
   Check after approval: `active` with close_time < now() = 0.
4. **Resolution ingestion.** Spike: fetch real closed markets from Polymarket
   and Kalshi public APIs, save fixtures under internal/ingest/*/testdata, and
   document which fields give outcome + resolved time. No guessed field names.
   Then: migration adding `resolved_outcome_id`, `resolved_at` (write it, stop
   and ask before applying), adapter fetch for recently-closed markets,
   idempotent upsert. Check: ≥ 20 resolved markets stored; list them for
   Miracle's hand-check.
5. **Space reclaim plan.** After 2 is deployed, measure TOAST again and propose
   VACUUM FULL vs pg_repack vs plan upgrade with lock impact on the quotes
   loop. Stop and ask. Check: DB < 500 MB.

## Stop and ask
Applying migrations or bulk UPDATE/DELETE on prod; VACUUM of any kind;
Supabase plan/billing; server/host config or deploys; enabling spread or
Telegram; any order-placing/trading code; new dependencies; deleting any
data; paid LLM/API usage; pushing; starting Phase 2+.

## How to work
Test-first. Plan subagent before any design (items 2–4). Fresh reviewer
subagent per item before committing. Worktrees for parallel agents. Use
installed skills (autonomous-build, karpathy-check, code-review). One item =
one or more small conventional commits with WHY notes.

## Done means
Tests and lint green; a CHANGELOG line per item; an entry in docs/progress.md;
a final "For Miracle" list (approvals needed, host changes, hand-checks).
