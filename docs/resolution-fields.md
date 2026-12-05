# Resolution fields (spike, 2026-12-05)

Which venue fields say a market resolved, to what, and when. Every claim
below was checked against real public-API responses; fixtures are in
`internal/ingest/*/testdata/*_2026-12-05.json` and parsed by
`parseResolution` in each adapter package.

## Polymarket (Gamma)

| Need | Field | Notes |
|---|---|---|
| Fetch closed markets | `GET /markets?closed=true&limit=50&id=A&id=B…` | Repeated `id` works. **Without `closed=true` the same call returns `[]`. Without `limit` it returns only 20 of 50 ids** (default page size), silently. |
| Is it resolved? | `umaResolutionStatus == "resolved"` **or** `resolutionStatus == "resolved"` | UMA-oracle markets use the first, auto-resolved markets the second. 200/200 sampled closed markets had one of them. `closed=true` alone is not enough. |
| Winner | index `i` where `outcomePrices[i] == "1"`, every other `"0"` | `outcomePrices` and `clobTokenIds` are JSON-encoded arrays inside strings, parallel by index. `clobTokenIds[i]` is our `outcomes.venue_outcome_id`. |
| Resolved at | `closedTime` | Format `2026-12-05 02:54:18.619336+00` (not RFC3339). For UMA markets `umaEndDate` holds the same instant. |

Seen but not recorded: `fallbackResolutionType: "equal_split"` exists; no
split payout was observed, so any price other than exactly `"1"`/`"0"` is
skipped. `umaResolutionStatuses` is a history list (e.g. `["proposed",
"proposed"]` on a resolved market): ignore it.

## Kalshi (external-api, keyless)

| Need | Field | Notes |
|---|---|---|
| Fetch settled markets | `GET /markets?status=settled&series_ticker=S` | Same scopedSeries allowlist as ingestion. |
| Is it resolved? | `status` is `"finalized"` | The query says `settled`, the response says `finalized` (same drift as `open`/`active`). Code accepts both. |
| Winner | `result` = `"yes"` or `"no"` | Matches our outcome ids `yes`/`no`. Only these two values were observed (157 KXF1RACE + 3 KXBTCD markets); anything else is skipped. |
| Resolved at | `settlement_ts` (RFC3339) | `close_time` is when trading stopped, not settlement. |

## Rule

Record a resolution only when the venue says resolved AND there is exactly
one winning outcome AND the timestamp parses. Otherwise skip and retry on a
later pass. A wrong resolution corrupts every score built on it; a missing
one only delays them.
