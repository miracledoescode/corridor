# Corridor — CLAUDE.md

## What this is
Corridor is my own prediction-market agent: a data layer that captures every
market and quote across Polymarket and Kalshi, plus a forecasting agent that is
scored against the market. Build it for myself; IF it proves an edge, use it to
make money. Paper only until the money gate in docs/archive/PLAN.md passes.

## Current phase
Paused, no new features. (Dec 2026: prediction markets dropped, see
docs/progress.md D21–D23.) Maintenance and docs only.

## Where things live
- **Plan (archived, cancelled after Phase 1):** docs/archive/PLAN.md
- **Current handoff:** docs/handoff-wrapup.md (earlier: docs/archive/handoff-phase0-1.md)
- **Progress log (append-only):** docs/progress.md
- **Ops / connection rules:** RUNBOOK.md (read before touching DB or connection code)
- Go daemon: cmd/corridord, internal/{ingest,store,api,cache}
- Parked (do not build or extend): internal/spread, internal/notify, web/
- Python matcher: match/ (uv). Agent: cancelled (D22), never built
- Archive: docs/archive/

## Stack and commands
- Go 1.26, sqlc, chi, slog. Python 3.12 + uv, pydantic.
- Supabase Postgres + pgvector via the transaction POOLER (:6543), pgx simple
  protocol. Redis = live top-of-book only.
- `make test` (Go tests) · `make run` (corridord locally) · `make sqlc` ·
  `make migrate` · `make verify` · `make backup` · `make up` / `make down`
- Matcher: `cd match && uv run python -m jobs.run_match`

## Invariants
1. INGESTION NEVER GOES DOWN, AND QUOTE HISTORY IS NEVER DELETED. Solve space
   problems by dedupe/compaction or a plan upgrade, never by deleting quotes.
2. Venue isolation: per venue, separate supervised metadata and quote loops;
   one failing or slow loop never affects another.
3. Raw venue payloads always stored in JSONB next to normalized rows.
4. Idempotent upserts; re-runs never duplicate.
5. NUMERIC for prices and probabilities. Never float in storage.
6. PAPER ONLY: no code that places orders, signs transactions or moves money
   until docs/archive/PLAN.md Phase 4's gate passes and I approve Phase 5.
7. Crypto price markets match by the structured parser (asset, strike,
   comparator, deadline, price source). EXACT only when every field agrees;
   embedding similarity alone never produces EXACT.
8. Every forecast is stored with the market price at forecast time, the model
   and an input hash, so it can be scored honestly later.
9. Identified User-Agent on every venue request; respect rate caps. Kalshi
   scopedSeries is an allowlist: read its guardrail comment before adding.
10. Spread engine and Telegram stay off (SPREAD_ENABLED / TELEGRAM_ENABLED
    default false). Don't enable or extend them.
11. Plan before executing: in any new area propose the file tree / migration /
    diff first. Small conventional commits (feat:/fix:/chore:).
12. Ask before adding any dependency.

## Data and secrets
- No secrets in code or commits; .env only. If you see a key, stop and tell me.
- The live Supabase DB is production. Read-only queries are fine. Migrations,
  bulk UPDATE/DELETE, VACUUM and anything that locks a table: stop and ask.
- Never delete quotes, markets, matches or events rows.

## Config (env)
DB_URL, REDIS_URL, QUOTE_RETENTION_DAYS (36500 = never prune),
SPREAD_ENABLED=false, TELEGRAM_ENABLED=false, POLYMARKET_*_URL,
KALSHI_BASE_URL (keyless external-api host), GROQ_API_KEY, USER_AGENT_CONTACT.
See .env.example.

## Git
Commit locally after each work item. Never push. Never force anything.

## Founder context
I am learning while building. For every non-obvious decision, add a short
"WHY:" paragraph in the commit message or comment. Teach, don't dumb down.

If the specs and this file disagree, stop and ask.

## Request templates
Bug report. Observed: <what happened, exact output/logs>. Expected: <what
should happen>. Repro: <steps/command>. Recent changes: <last commits>.
Investigate root cause BEFORE proposing a fix; show me the evidence chain,
then the minimal fix, then the regression test that would have caught it.

Review this diff as a senior principal and a cybersecurity engineer: correctness, idempotency, venue
isolation, error handling, SQL safety, secrets hygiene. For each issue:
severity (blocker/should-fix/nit), why it matters, the fix. Then confirm:
does anything here risk the prime directive (ingestion uptime)?

Explain <concept/file/decision> like I'm a backend dev seeing it for the
first time: what it does, why it's here instead of the alternatives, how it
fails, and one exercise that would prove I understand it.
