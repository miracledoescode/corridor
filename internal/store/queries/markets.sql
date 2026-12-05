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
WHERE (markets.title, markets.resolution_criteria, markets.close_time, markets.status)
          IS DISTINCT FROM
      (EXCLUDED.title, EXCLUDED.resolution_criteria, EXCLUDED.close_time, EXCLUDED.status)
   OR markets.last_seen < now() - interval '24 hours';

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

-- name: ActiveMarketIDs :many
SELECT m.venue_market_id
FROM markets m
JOIN venues v ON v.id = m.venue_id
WHERE v.slug = $1
  AND m.status = 'active'
  AND (m.close_time IS NULL OR m.close_time > now())
ORDER BY m.id;
