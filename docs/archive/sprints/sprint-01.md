> **Superseded: paused 2026-12-05.** Corridor is paused (see docs/progress.md D21–D23 and README.md). Kept for history; do not act on this plan.

> **SUPERSEDED 2026-12-05** by docs/PLAN.md and docs/handoff-phase0-1.md. Kept for history.

# Sprint 01 — Data layer you can trust, first forecasts

**Dates:** Sat Dec 5 – Fri Dec 18, 2026 (2 weeks)
**Owner:** Miracle (Claude Code builds; Miracle reviews/approves every diff per CLAUDE.md)

## Sprint goal
Corridor keeps every quote from now on, stays under the database limit, records how
markets resolve, and the agent writes its first stored forecasts.

## Capacity
| | |
|---|---|
| Team | 1 (Miracle), no classes after Dec 5 |
| Availability | 10 h/week × 2 = **20 ideal hours** |
| Velocity history | None (first sprint), so estimates are in ideal hours, not points |
| Buffer (20%) | 4 h |
| **Committable** | **16 h** |
| **Committed** | **17 h across 7 stories** (+1 stretch); buffer trimmed to 3 h (15%) |

## Where we start (live DB, Dec 5)
- Ingestion live; last quote ~minutes old.
- Quotes before Nov 28 were deleted by the 7-day retention prune → 83K quotes left.
  Retention set to 36500 days in `.env` on Dec 5 (needs a corridord restart to take effect).
- DB 533 MB (free tier is 500 MB). `markets` = 434 MB: raw JSON 174 MB + ~180 MB bloat.
  Cause: every metadata loop rewrites every market row (`ON CONFLICT DO UPDATE` with no
  change check) — see `internal/store/queries/markets.sql`.
- All 45,914 markets say `active`: adapters only fetch open markets and hard-code
  `Status: "active"`, so nothing is ever marked closed, and no resolution is stored.
- Nigeria/Bayse/NGN removed from docs and `internal/spread/fx.go` deleted (Dec 5).
- World Cup dropped as the focus (Dec 5). All 124 existing EXACT matches were World Cup,
  so cross-venue matching restarts from zero for the new focus.

## Focus market: crypto price levels
BTC/ETH daily, weekly and monthly price-target markets. Chosen because they resolve
fastest (daily), so forecasts get scored inside this sprint, and they trade on both
venues. Live Polymarket set on Dec 5: ~67 markets, ~$4.9M volume in 24h.
Honest expectation: an LLM agent is unlikely to beat these markets. They are for
building and proving the forecast → resolve → score loop, not for finding edge.

## Stories (in order)

### 1. Ops: restart with retention off + commit cleanup — 1 h
- AC: corridord restarted; log line shows `retention_days=36500`; Nigeria-removal
  changes committed **from Windows git** (`chore: remove Nigeria/Bayse/NGN scope`).
- AC: on Dec 13, `min(time)` on quotes is still ≤ Dec 5 (proves nothing pruned).
- Deps: none. Unblocks everything.

### 2. Stop markets churn + reclaim space — 3 h
- Make the market upsert skip unchanged rows (compare a content hash or
  `IS DISTINCT FROM`), and decide how `last_seen` is tracked without rewriting the
  whole row every loop. Propose diff + WHY first.
- AC: re-running the metadata loop twice changes 0 rows the second time (test).
- AC: dead tuples on `markets` stop growing (check `pg_stat_user_tables`).
- AC: space reclaimed and DB back under 500 MB. If that needs `VACUUM FULL`
  (locks `markets`), run it only with explicit approval, off-peak, after confirming
  the quotes loop doesn't wait on the markets table.
- Deps: 1.

### 3. Closed-market lifecycle — 3 h
- Mark markets `closed` when they leave the venue's open list or `close_time` passes,
  instead of hard-coding `active`.
- AC: table-driven test per venue; count of `active` with past `close_time` = 0 after a run.
- Deps: 2 (same upsert path).

### 4. Resolution ingestion (spike + migration) — 4 h
- Spike (1 h): confirm from the live APIs which fields give the resolved outcome
  and time for Polymarket and Kalshi. Save sample payloads as test fixtures. No
  guessing field names.
- Build (3 h): migration adding `resolved_outcome_id`, `resolved_at` (+ raw kept);
  adapter fetch for recently-closed markets; idempotent upsert.
- AC: ≥ 20 real resolved markets stored with correct outcomes, spot-checked by hand.
- Deps: 3. **Critical path** — no resolutions, no scoring.

### 5. Rewrite scope in CLAUDE.md / AGENTS.md — 1 h
- New direction: forecasting/trading agents on top of the data layer. Prime
  directive (ingestion never goes down, history never deleted) stays.
- Decide and write down: what "no execution" becomes (e.g. paper-only until the
  scorer shows an edge over N resolved markets). Park spread/notify/web explicitly.
- Remove the retention pruner's "safe to delete" framing from RUNBOOK/DESIGN.
- Deps: none. Must land before 6.

### 7. Kalshi crypto scope — 1 h
- Spike: confirm from Kalshi's live public API which series hold BTC/ETH daily and
  weekly price markets (current allowlist only has yearly `KXBTCY`, `BTCMINMAXY`).
  Do not guess tickers; save a fixture.
- Add them to `scopedSeries` with a comment; verify row counts stay small (the
  187K-row parlay incident is why the allowlist exists).
- AC: Kalshi crypto markets ingesting; first crypto EXACT matches proposed by the matcher.
- Deps: 1. Feeds 6 (cross-venue context) and the Phase 2 acceptance.

### 6. Forecasts table + agent skeleton (paper only) — 4 h
- Migration: `forecasts` (market_id, forecast_time, p_yes NUMERIC,
  market_price_at_forecast NUMERIC, model, reasoning, input_hash UNIQUE).
- `agent/forecast.py` (uv, pydantic structured output, model from env): for a
  given set of open markets, reads title, criteria, recent quotes and EXACT
  cross-venue matches; writes one forecast each. Cached by input hash.
- Target set: open BTC/ETH daily and weekly price markets.
- AC: one cron-safe run writes forecasts for 25 markets; re-run writes 0 new rows;
  cost of the run logged.
- Deps: 5. No dependency on 4 (forecasts can accrue before resolutions do).

### Stretch: Scorer — 3 h
- Brier score and paper P&L of agent vs market price at forecast time, over
  resolved markets.
- Deps: 4 + 6. Daily crypto markets mean forecasts resolve within a day, so this
  is realistic inside the sprint if 4 and 6 land by ~Dec 15.

## Dependency map
```
1 ──► 2 ──► 3 ──► 4 ──► (stretch: scorer)
1 ──► 7 ──┐               │
5 ──► 6 ◄─┘───────────────┘
```
Critical path: 1 → 2 → 3 → 4 (11 h).

## Risks
- **DB over 500 MB → Supabase may go read-only → ingestion stops** (prime directive).
  → Story 2 is first after ops; watch size daily; if space-reclaim stalls, decide Pro
  ($25/mo) vs trimming stored raw JSON — never by deleting quotes.
- **VACUUM FULL locks `markets`.** → Only with approval, off-peak, after verifying
  venue isolation (quotes loop doesn't block on the markets table).
- **Venue resolution data is unclear/inconsistent.** → Spike first, fixtures from real
  payloads; if one venue can't provide it, ship the other and log the gap.
- **No always-on host yet.** If the laptop sleeps, quotes have gaps that can't be
  backfilled. → Out of scope this sprint but tracked; note gaps rather than hide them.
- **Single person / learning while building.** → Every non-obvious change ships with
  a WHY; small conventional commits; buffer covers rework.
- **Git line endings:** the Linux VM's git sees the Windows CRLF checkout as "every
  file modified". → Commit from Windows git only.

## Out of scope (parked)
Spread engine, Telegram alerts, FX, web dashboard, live trading/execution.
