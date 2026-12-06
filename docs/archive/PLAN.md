> **Superseded: paused 2026-12-05.** Corridor is paused (see docs/progress.md D21–D23 and README.md). Kept for history; do not act on this plan.

# Corridor — Plan

_Last updated: 2026-12-05. This supersedes `docs/sprints/sprint-01.md` (to be rewritten
against this plan)._

## Goal
Build a forecasting/trading agent for my own use. **If** it proves it can beat the
market, use it to make money in prediction markets.

Money only comes from beating the market's existing price, net of fees, so evidence
(not hope) gates real money. Scope: prediction markets first; other trading only as a
later phase if the agent shows edge here.

## Phases

| Phase | Goal | Done when |
|---|---|---|
| 0 — Re-point | Repo and docs describe only this goal | `CLAUDE.md`/`AGENTS.md` rewritten; spread engine + Telegram off by config; quote retention off; Go available where Claude builds |
| 1 — Trustworthy data | Every quote kept; every market's life (open → closed → resolved) known; DB under its limit | No quotes deleted; 0 `active` markets past close time; ≥ 20 resolutions hand-checked; DB < 500 MB |
| 2 — Crypto coverage | BTC/ETH price-level markets from Polymarket and Kalshi, correctly paired | Kalshi crypto series ingesting; structured-parser matching; 0 false EXACTs in a 30-match spot-check |
| 3 — Forecast loop | The agent I use daily: forecasts, then gets scored against the market | Forecasts stored idempotently; scorer shows agent vs market Brier score and paper P&L net of fees; N for the money gate set |
| 4 — Edge search | Find where the agent actually beats the market | **Money gate:** positive paper P&L net of fees and better Brier than market over N resolved markets in a category — or evidence that it doesn't |
| 5 — Small live trading | Only if the gate passes | Hard position/loss caps + kill switch; every trading-code change approved by me; venue terms checked for my jurisdiction before funding. Claude writes code, never places trades |

## Decisions (2026-12-05)
- **Focus market:** crypto price levels (BTC/ETH daily, weekly, monthly) — chosen for
  fast resolution to prove the loop, not because an agent is expected to beat them.
- **Dropped:** Nigeria/Bayse/NGN FX; World Cup as the focus.
- **Spread engine + Telegram:** turned off by config, code kept.
- **Polymarket ingestion:** stays broad (top by 24h volume, all categories).
- **Kalshi:** non-crypto series keep ingesting; crypto series added in Phase 2.
- **Matching for crypto:** structured parser (asset, strike, comparator, deadline,
  price source). EXACT only when every field agrees. Embeddings alone never make EXACT.
- **Trading:** paper only until the Phase 4 gate passes.
- **History:** World Cup markets/matches/quotes stay in the DB. Nothing is deleted.

## How we work
- Plan before executing. Each phase starts with a proposed change list (files,
  migrations, diffs) that Miracle approves before any edit.
- Small conventional commits with a WHY for every non-obvious decision.
- Commit from Windows git (the Linux VM's git sees CRLF line endings as changes).
- Each phase ends with a check against its "done when" before the next starts.
