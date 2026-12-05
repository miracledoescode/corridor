-- name: GetVenueIDBySlug :one
SELECT id FROM venues WHERE slug = $1;

-- name: UpsertMarketBatch :batchexec
-- Batched upsert: one round trip for the whole metadata sweep instead of a
-- BEGIN/INSERT/COMMIT per market. WHY this matters: corridord talks to a
-- REMOTE Supabase, so per-market transactions meant ~4 network round trips ×
-- hundreds of markets ≈ tens of seconds of latency every cycle, which froze
-- the venue's quote loop. pgx sends a batch in one round trip (and under the
-- pool's simple-protocol mode, as one combined query — pooler-safe).
INSERT INTO markets (venue_id, venue_market_id, title, resolution_criteria, close_time, status, raw)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (venue_id, venue_market_id) DO UPDATE SET
    title               = EXCLUDED.title,
    resolution_criteria = EXCLUDED.resolution_criteria,
    close_time          = EXCLUDED.close_time,
    status              = EXCLUDED.status,
    raw                 = EXCLUDED.raw,
    last_seen           = now()
-- WHY the WHERE: every sweep re-sends every open market, and `raw` carries
-- volatile fields (volume, prices) that change every loop. Rewriting the row
-- re-TOASTs raw each time, which left ~140 MB of dead TOAST in markets. Now a
-- row is rewritten only when a normalized field changes, or once per 24h so
-- raw never goes more than a day stale (invariant 3). Prices live in quotes.
-- A skipped conflict writes no new row version (only a row lock until
-- commit). last_seen therefore means "last rewrite": up to ~24h old for a
-- market still in the sweep, so never use it to detect absence.
-- Resolution fields must NOT be written through this upsert: it would skip them.
-- A resolved market is final: it is never rewritten or reopened.
WHERE markets.resolved_at IS NULL
  AND ((markets.title, markets.resolution_criteria, markets.close_time, markets.status)
          IS DISTINCT FROM
       (EXCLUDED.title, EXCLUDED.resolution_criteria, EXCLUDED.close_time, EXCLUDED.status)
       OR markets.last_seen < now() - interval '24 hours');

-- name: UpsertOutcomeBatch :batchexec
-- Resolves market_id inline from (venue_id, venue_market_id) so outcomes need
-- no surrogate id handed back from the market upsert — the whole metadata
-- write becomes two batches (markets, then outcomes) in one transaction.
INSERT INTO outcomes (market_id, venue_outcome_id, label)
SELECT m.id, sqlc.arg(venue_outcome_id), sqlc.arg(label)
FROM markets m
WHERE m.venue_id = sqlc.arg(venue_id)
  AND m.venue_market_id = sqlc.arg(venue_market_id)
ON CONFLICT (market_id, venue_outcome_id) DO UPDATE SET
    label = EXCLUDED.label
-- WHY: same no-churn rule as markets.
WHERE outcomes.label IS DISTINCT FROM EXCLUDED.label;

-- name: CloseExpiredMarkets :execrows
-- Marks this venue's recently-expired markets closed (handoff item 3).
-- WHY in the metadata write: adapters only ever emit open markets, so
-- nothing else would ever move a market out of 'active'. Only status changes,
-- so raw's TOAST is reused (no churn).
-- WHY the 1-hour window: older expired rows (43,006 on 2026-12-05) are a bulk
-- UPDATE that needs approval (docs/sql/2026-12-05-close-expired-markets.sql);
-- a deploy must never run it implicitly. Measured on prod: a 7-day window
-- would have closed 1,488 backlog rows on the first pass, 1 hour closes 2.
-- ponytail: markets that expire during a >1h metadata outage stay 'active';
-- rerun that backfill SQL (idempotent) after such an outage.
UPDATE markets
SET status = 'closed'
WHERE venue_id = $1
  AND status = 'active'
  AND close_time <= now()
  AND close_time > now() - interval '1 hour';

-- name: PendingResolutionIDs :many
-- Markets of this venue past close_time in the last 7 days with no recorded
-- result. WHY 7 days: quotes only go back to 2026-11-28, so older results
-- have nothing to score against yet; older ones are a gated backfill.
-- Early settles (D17): Kalshi's sweep returns every settled ticker, so those
-- get recorded anyway; Polymarket's still wait for close_time.
SELECT m.venue_market_id
FROM markets m
JOIN venues v ON v.id = m.venue_id
WHERE v.slug = $1
  AND m.resolved_at IS NULL
  AND m.close_time <= now()
  AND m.close_time > now() - interval '7 days'
ORDER BY m.id;

-- name: RecordResolutions :execrows
-- One statement for the whole batch (parallel arrays). WHY the join to
-- outcomes instead of a subquery: a winner we don't know as an outcome must
-- record nothing, not "resolved with no winner". Idempotent: rows that
-- already have resolved_at are left alone.
UPDATE markets m
SET resolved_outcome_id = o.id,
    resolved_at         = r.resolved_at,
    status              = 'closed'
FROM (SELECT unnest(sqlc.arg(venue_market_ids)::text[])         AS venue_market_id,
             unnest(sqlc.arg(venue_outcome_ids)::text[])        AS venue_outcome_id,
             unnest(sqlc.arg(resolved_ats)::timestamptz[])      AS resolved_at) r
JOIN outcomes o ON o.venue_outcome_id = r.venue_outcome_id
WHERE m.venue_id = sqlc.arg(venue_id)
  AND m.venue_market_id = r.venue_market_id
  AND o.market_id = m.id
  AND m.resolved_at IS NULL;

-- name: ActiveMarketIDs :many
SELECT m.venue_market_id
FROM markets m
JOIN venues v ON v.id = m.venue_id
WHERE v.slug = $1
  AND m.status = 'active'
  AND (m.close_time IS NULL OR m.close_time > now())
ORDER BY m.id;
