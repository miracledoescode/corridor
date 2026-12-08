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

## 2026-12-05 — claude-code — item 3: closed lifecycle
- Partial (code done; backfill BLOCKED on approval). Each venue's metadata
  write now closes that venue's markets whose close_time passed in the last
  hour (CloseExpiredMarkets, same transaction as the upsert). A venue
  re-sending a closed market with a future close_time reopens it.
- Tests: TestMetadataPassClosesExpiredMarkets (per venue: future, expired 10m,
  expired 2h, already closed, no close_time; venue isolation; idempotent
  re-run; reopen). Adapter tests already prove both venues drop
  closed/expired payloads, so adapters keep emitting "active" for what they
  send. Full suite green with TEST_DB_URL on local postgres:16.
- Prod read-only check 2026-12-05 08:59 UTC: expired-but-active = kalshi 421,
  polymarket 42,585 (43,006). Within 1h: 2; within 7d: 1,488. DB 534 MB.
- Backfill SQL written and dry-run locally (12,003 seeded rows → 0 left):
  docs/sql/2026-12-05-close-expired-markets.sql. **STOP: Miracle approves and
  runs it.** Then check `active` with close_time <= now() = 0.
- Decisions:
  - D15 Ongoing closer uses a 1-hour window so a deploy never runs the gated
    backfill implicitly (Plan review: 7 days would have closed 1,488 backlog
    rows). Ceiling: a >1h metadata outage leaves rows active → rerun the SQL.
  - D16 No "absent from the open list" detection. WHY: Polymarket's sweep is
    top-500 by volume (absence ≠ closed) and a failed Kalshi series would look
    like mass absence. Early-closed markets get closed by item 4's
    venue-reported status instead. **Miracle to confirm.**
- Known cost: no close_time index and markets_status_idx is unselective until
  the backfill runs, so the closer and ActiveMarketIDs scan the ~70 MB heap.
  Gets cheap after the backfill. match/matcher/pair_llm.py filters status
  only, so it sees expired rows until then.

## 2026-12-05 — claude-code — item 4: resolution ingestion
- Partial: spike + parsers on development; migration + store + resolve loop
  on local branch `phase1-resolutions` (NOT merged). **BLOCKED on approval
  of migration 004.**
- Spike (on development): real fixtures in internal/ingest/*/testdata,
  parseResolution per venue with table tests, docs/resolution-fields.md.
  Findings: Polymarket `closed=true` ≠ resolved (needs umaResolutionStatus or
  resolutionStatus = "resolved", winner = outcomePrices "1"); Gamma id lookup
  returns [] without `closed=true` and only 20 of 50 ids without `limit`;
  Kalshi answers `status=settled` with `status: "finalized"`.
- Branch `phase1-resolutions` (commits bfdf41b, 527de48): migrations/004
  (nullable resolved_outcome_id + resolved_at, FK added NOT VALID, SET LOCAL
  lock_timeout 3s), a third supervised loop per venue (off by default,
  RESOLUTION_POLL_INTERVAL_S, D19), Polymarket batched id lookup (a failed
  batch is skipped, not fatal), Kalshi settled sweep inside scopedSeries
  bounded by min_close_ts = now-7d, one-statement
  idempotent RecordResolutions that records only a winner that is one of our
  outcomes, and resolved markets never rewritten/reopened by the upsert.
- Tests: TestRecordResolutions (pending window, known/unknown winner,
  idempotent, no overwrite, no reopen), TestResolveLoop (records; no venue
  call when nothing pending), adapter TestFetchResolutions for both venues
  (batching + limit + closed=true; settled + id filter). Migration 004
  applied cleanly to the local test DB. Full suite green.
- Live dry run (nothing written; pending set exported read-only from prod):
  kalshi 23/23 resolved, polymarket 1,428/1,466, 0 winners outside our
  outcomes. 25-row sample for hand-check: docs/resolution-handcheck-2026-12-05.md.
  KXBTCY's settled sweep timed out once (skipped, retried next cycle).
- Decisions:
  - D17 Pending set = past close_time within 7 days, unresolved. Older
    markets (~41.5k) are a separate, gated backfill. Known gap: a market the
    venue settles before its close_time stays `active` (and quoted) until
    close_time passes — seen live: KXF1RACE-LASV26-* settled 2026-11-22.
    **Miracle to decide** if early settles matter now (fix: include active
    tickers in the Kalshi settled sweep, which costs nothing extra).
  - D18 Migration 004 and its code live on a branch because corridord
    auto-applies migrations at startup and exits on failure.
  - D19 Resolution loop is off until approved (RESOLUTION_POLL_INTERVAL_S
    defaults to 0; 0/negative = kill switch). WHY: a fresh reviewer caught
    that deploying with it on would run the ~1,450-row bulk UPDATE with no
    approval step. Enable with 600 once 004 is applied.
- Milestone review (fresh reviewer, items 3–4): fixed default-on loop, no
  kill switch, FK validation scan under ACCESS EXCLUSIVE, Polymarket
  all-or-nothing batches, unbounded Kalshi settled sweep. Confirmed no
  wrong-winner path (o.market_id = m.id pins Kalshi's shared yes/no ids).
  Skipped nits: resolve-loop errors overwrite the venue's LastErr/Restarts
  (status only; health reads the quote loop); item-3 closer has no
  close_time index (see item 3 known cost).
- Approval needed, in this order: (1) apply 004 by hand on the direct/session
  connection (not :6543), (2) merge `phase1-resolutions`, deploy, (3) set
  RESOLUTION_POLL_INTERVAL_S=600 and restart. First pass records ~1,450
  resolutions (a bulk UPDATE of that many rows). (4) Check:
  `SELECT count(*) FROM markets WHERE resolved_at IS NOT NULL` ≥ 20.

## 2026-12-05 — claude-code — item 5: space reclaim plan
- Done as a proposal (nothing run): docs/space-reclaim-proposal.md. Baseline
  09:02 UTC: DB 534 MB; markets 435 MB (TOAST 359 MB, ~140 MB dead);
  quotes index 47 MB for a 9.7 MB heap (~40 MB bloat); outcomes ~10–15 MB.
  pg_repack 1.5.2 available, not installed. Recommendation: REINDEX
  CONCURRENTLY the quotes index now; pg_repack markets+outcomes (or Pro
  plan); avoid VACUUM FULL (pauses quote capture). **Miracle decides.**

## 2026-12-05 — claude-code — For Miracle
Queue 0–5 worked. Suite green (`go vet`, `go test ./...` with TEST_DB_URL on a
local postgres:16). Everything committed locally, nothing pushed.

Do today:
1. **URGENT, before 22:49 UTC:** `docker compose up -d --build corridord`.
   The running container still has QUOTE_RETENTION_DAYS=7 and prunes quotes
   every 24h (deleted 51,336 at its last start). See the URGENT entry above.
2. Then check its log for `spread engine disabled` and `retention_days=36500`.

Approve and run (stop-list items, in order):
3. Item 3 backfill: docs/sql/2026-12-05-close-expired-markets.sql (~43k
   rows, batched). Check after: `active` with close_time <= now() = 0.
4. Item 4: apply migrations/004 by hand on the direct/session connection,
   merge `phase1-resolutions`, deploy, set RESOLUTION_POLL_INTERVAL_S=600.
   First pass writes ~1,450 resolutions. Check `resolved_at IS NOT NULL` ≥ 20.
5. Hand-check the 25 rows in docs/resolution-handcheck-2026-12-05.md
   against the venue sites (ideally before step 4).
6. Item 5: pick a space plan (docs/space-reclaim-proposal.md). Cheapest first
   step: REINDEX CONCURRENTLY the quotes index. Also check whether Supabase
   shows a read-only warning at 534 MB.

Confirm or overrule:
- D13 raw excluded from the change check (daily refresh instead).
- D16 no "absent from the open list" closing.
- D17 early settles stay `active` until close_time (cheap Kalshi fix ready).
- D19 resolution loop off until you enable it.

After deploy: `n_tup_upd` on markets stays flat over 5 min (item 2).

Still gated: resolution backfill for markets closed >7 days ago (~41.5k).
Local leftovers you can delete: the `corridor-testdb` container (recipe to
recreate it is in RUNBOOK.md).
## 2026-12-05 — claude-code — session 2: approvals applied (Miracle present)
Miracle approved in chat: container rebuild, item 3 backfill, migration 004 +
merge + resolution loop on, Kalshi early-settle fix, quotes REINDEX
CONCURRENTLY. Confirmed D13 and D16. Older-than-7-days resolution backfill:
not today.
- Merged `phase1-resolutions` into development (74056a3).
- D20 Kalshi early settles (replaces D17's known gap for Kalshi): the settled
  sweep returns every settled ticker in the 7-day window, not only pending
  ids; RecordResolutions writes only unresolved markets we store (08418f7,
  tests in kalshi adapter + store). Polymarket early settles still wait.
- Prod, ~09:38–09:47 UTC: migration 004 applied by hand on :5432 with
  goose_db_version row 4 (boot then said "no migrations to run, version 4");
  container rebuilt with RESOLUTION_POLL_INTERVAL_S=600 (added to .env);
  backfill closed 43,007 markets (check = 0); REINDEX CONCURRENTLY
  quotes_outcome_time_idx 46 MB → 3 MB, DB 552 → 509 MB (still over 500).
- Resolutions recorded: polymarket 1,428, kalshi 22.
- INCIDENT (my fault): my prod read-only checks began with a plain
  `SET default_transaction_read_only = on`. Supavisor reused those server
  connections for corridord, so its writes failed as read-only from ~09:00 to
  ~09:46 UTC (hour 08 = 3,730 quotes, 09:00–09:42 ≈ 0). Fixed by running
  `SET ... = off` through both ports until every SHOW read off; 0 errors
  since, quote loops polling normally. Rule added to RUNBOOK.md.
- Noticed, not investigated: no quotes at all 01:00–06:59 UTC today, before
  this session started (PC asleep? old container?).

## 2026-12-06 — claude-code — wrap-up: Corridor paused
- Did: saved Miracle's wrap-up instruction as docs/handoff-wrapup.md.
- Decisions (requested as D12–D14; those ids are already used above, so
  numbered after D20 to keep the log unambiguous):
  - D21 (asked as D12) Prediction markets dropped; Corridor is paused, not archived.
  - D22 (asked as D13) Agent plan Phases 2–5 (docs/PLAN.md) cancelled.
  - D23 (asked as D14) Repo stays public; README becomes a case study.
- Next / blocked: secrets scan of full history, then merge into main.

## 2026-12-06 — claude-code — wrap-up item 4: live DB numbers
- Check: one `BEGIN READ ONLY; …; COMMIT;` through DB_URL (pooler :6543),
  as of 2026-12-06 08:12:02 UTC; `SHOW default_transaction_read_only` → off after.
  - markets: kalshi 639, polymarket 45,581, total 46,220; outcomes 92,440
  - resolutions: kalshi 22, polymarket 1,615, total 1,637
  - quote rows: 111,589, first 2026-11-28 21:07:18 UTC, last 2026-12-06 08:11:53 UTC
  - market_matches: EXACT 124 (all 124 human-reviewed), CHECK_TERMS 3 (1 reviewed)
  - markets first_seen from 2026-06-17 02:16 UTC; DB size 510 MB
- Note: quotes start 2026-11-28 because the old 7-day retention prune
  deleted earlier history before D8 set it to 36500 days.

## 2026-12-06 — claude-code — wrap-up items 1–6 done, 7 waiting
- Item 1: grep of all 98 commits (all refs) for keys, tokens, private keys,
  DB/Redis URLs with passwords, .env files → no secrets; only local test
  creds, placeholders and a test fixture token. No scanner installed.
- Item 2: development (already containing phase1-resolutions) merged into
  main, --no-ff (beb1755). Go tests green incl. DB integration (0 skips).
  No branches deleted.
- Item 3: PLAN.md, handoff-phase0-1.md, sprints/ archived with banners;
  handoff-wrapup.md kept live. Current phase = Paused.
- Item 5: README rewritten; "How it was built" is a draft for Miracle.
- Item 6: *.dump ignored. Stray-file deletions and item 7 await Miracle.

## 2026-12-06 — claude-code — wrap-up item 7: backup FAILED, corridord left running
- `make backup` via session pooler :5432 failed twice mid-COPY of markets
  (454 MB of the 510 MB DB): "SSL connection has been closed unexpectedly",
  after ~8 min and then ~4 min (second try had TCP keepalives). The direct
  host is IPv6-only and unreachable from this network (a phone hotspot).
- Two incomplete dumps left in backups/ (not deleted, not valid).
- After each try: 0 corridord ERROR/WARN, pooler search_path and
  read_only clean on both ports. `make down` NOT run: no verified backup.

## 2026-12-07 — claude-code — wrap-up item 7: retry blocked, project paused
- Third `make backup` failed at connect: pooler says "tenant/user ... not
  found". Supabase MCP list_projects (read-only): project `corridor` status
  INACTIVE (paused), not deleted.
- Docker: corridor-corridord-1 and corridor-redis-1 no longer exist (removed,
  not just stopped); corridor-testdb exited ~37h ago. Not done by
  claude-code in this session; ingestion is already down.
- No verified backup exists yet. backups/ holds 3 unusable files (two
  partial, one 0-byte). Nothing deleted.
- Next: Miracle restores the project (or downloads Supabase's own backup),
  then back up and verify; then pause again.

## 2026-12-08 — claude-code — closing up shop: one history, all branches equal
- Miracle: "leave everything", stop the backup, make every branch the same.
  Backup NOT taken; Supabase project stays paused (INACTIVE).
- Found: origin/main had 16 Sept commits (PRs #16, #17) never merged into
  local main. Merged origin/claude/repo-review-saas-potential-nrp2j1
  (= origin/main + 1 docs commit) into main.
  - Taken from remote: CI workflow, CONTRIBUTING, SECURITY, issue/PR
    templates, matcher fixes + tests (index.py, k-NN search, pooler-safe
    resolution_diff, GROQ_MODEL), kalshi gofmt.
  - Kept local: spread/ and notify/ (parked behind off-by-default flags,
    invariant 10), corridord wiring, README, .env.example.
  - Dropped remote migrations 005/006: prod is at goose version 4 and
    migrations are embedded, so they would auto-apply on the next boot.
  - gofmt fixed in 5 files so CI's first run passes.
- Check: gofmt (LF blobs) clean; go vet + build ok; go test ./... with
  TEST_DB_URL all ok; match `uv run pytest` 18 passed.
- Local branches development, phase1-resolutions, staging fast-forwarded to main.
