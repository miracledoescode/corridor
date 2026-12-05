# Progress log

Append-only. Never rewrite past entries. Newest at the bottom.

Entry format:
```
## YYYY-MM-DD — <who: claude.ai | claude-code | miracle> — <item>
- Did: ...
- Check: <command/query> → <exact result>
- Decisions: D<n> <text> (if any)
- Next / blocked: ...
```

## 2026-12-05 — claude.ai — planning session
- Did: audit of repo + live DB; wrote docs/PLAN.md, CLAUDE.md/AGENTS.md rewrite,
  docs/handoff-phase0-1.md; removed Nigeria and World Cup scope; added parked
  flags and retention default in cmd/corridord (uncompiled — Go unavailable).
- Check: baseline numbers recorded in docs/handoff-phase0-1.md.
- Decisions: D1–D11 listed in docs/handoff-phase0-1.md (Claude Code copies them here).
- Next / blocked: server still prunes quotes until Miracle changes its env.

## 2026-12-05 — claude-code — decisions log (copied from docs/handoff-phase0-1.md)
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
- Check before work: `go build ./... && go vet ./... && go test ./...` → all ok.

## 2026-12-05 — claude-code — items 0+1: stale docs, verify Phase 0 code
- Did: archived DESIGN.md → docs/archive/DESIGN-saas-2026-09.md; README intro,
  status table (PLAN.md phases), Gemini→Groq, parked spread/notify; RUNBOOK
  "Space is managed without deleting quotes" section, free-tier wording removed.
  Committed Phase 0 code in pieces (fx.go, KXCLUBWC, flags+retention, .gitignore).
- Check: stale-reference `git grep` (handoff item 0) → no matches.
  `go build ./... && go vet ./... && go test ./...` → all ok, including
  TestParkedFeatureAndRetentionDefaults.
- Not checked: running corridord locally. WHY: startup runs goose migrations
  and the retention DELETE against DB_URL, which is prod; a second ingester on
  prod is not a read-only query. Local Postgres needs pgvector and no such
  image is on this machine (pulling one = download). Miracle checks the two
  log lines on the server after deploy.
- Decisions: D12 the Phase 0 "logs show spread engine disabled /
  retention_days=36500" check moves to post-deploy on the server (above).
- Next: item 2 (markets churn).

## 2026-12-05 — claude-code — URGENT: prod ingester on this machine still prunes
- Found: docker container `corridor-corridord-1` (restart=unless-stopped) on
  this Windows machine writes to the prod Supabase transaction pooler
  (:6543). Started 2026-12-04 22:49 UTC
  with the OLD build and `QUOTE_RETENTION_DAYS=7`; its startup prune logged
  `"deleted":51336,"retention_days":7`. The prune repeats every 24h, so the
  next one is ~2026-12-05 22:49 UTC.
- Not touched: restarting/recreating it is a host/deploy change (D11, stop
  list). Push notification sent to Miracle.
- Fix (Miracle): `.env` already has QUOTE_RETENTION_DAYS=36500 (compose
  reads it via env_file); the container just predates it. Run
  `docker compose up -d --build corridord` before 22:49 UTC. The new build
  also defaults to 36500 if the variable is missing.

## 2026-12-05 — claude-code — item 2: stop markets churn
- Done. UpsertMarketBatch only rewrites a row when title, criteria,
  close_time or status change, or when last_seen is >24h old (daily raw
  refresh). UpsertOutcomeBatch only rewrites on a label change. No migration.
- Tests: TestMarketUpsertSkipsUnchangedRows (identical pass, volatile-only
  raw change, title change, 24h refresh, label change; checks xmin).
  DB tests now refuse a non-local TEST_DB_URL (they migrate and DELETE).
  Ran against a throwaway local postgres:16 loaded with internal/store/schema.sql
  (no pgvector needed): `go test ./internal/store/` → all pass.
- Reviews: Plan subagent (design), fresh reviewer (diff). No uptime risk.
- Decisions:
  - D13 raw is NOT in the change comparison. WHY: raw holds volume/prices on
    both venues, so comparing it would still rewrite every active market every
    loop. Raw refreshes at most daily; prices live in quotes. Departs from the
    handoff's "IS DISTINCT FROM on raw/...". **Miracle to confirm.**
  - D14 last_seen now means "last rewrite" (up to ~24h stale). Item 3 must
    detect absence from the sweep's ID set in memory, never from last_seen.
- Check after deploy (Miracle): `SELECT n_tup_upd FROM pg_stat_user_tables
  WHERE relname='markets'` twice, 5 min apart → grows by ~0 except real changes
  and the once-a-day refresh.
- Skipped (reviewer nits): rows-actually-written count in logs; jitter on the
  daily refresh. Add if the n_tup_upd check is ambiguous.
