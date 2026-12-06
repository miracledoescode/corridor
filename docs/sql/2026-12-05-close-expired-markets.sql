-- Backfill: mark markets closed whose close_time has passed (handoff item 3).
-- NOT YET RUN. Bulk UPDATE on prod → needs Miracle's approval (CLAUDE.md, D10).
--
-- WHY it is safe for ingestion:
--   * Only `status` changes. raw/resolution_criteria are untouched, so the
--     existing TOAST chunks are reused (no TOAST growth).
--   * Batches of 5,000 ids, each its own short transaction, so row locks
--     never block the metadata loop's upsert for more than a moment.
--   * The quote loop only polls markets with close_time > now(); these rows
--     are already excluded from it, so quotes are unaffected.
--   * Nothing is deleted. Idempotent: re-running updates 0 rows.
-- Cost: ~42,940 new heap tuples (+ dead ones until autovacuum) and index
-- entries in markets_status_idx; heap is ~70 MB, so expect a few MB of bloat.
--
-- Run with psql against DB_URL (the pooler is fine; each statement is
-- autocommitted). Do it in 3 steps.

-- 1. Pre-check. Measured 2026-12-05 08:59 UTC: kalshi 421, polymarket 42,585
-- (43,006 total; grows until the backlog is cleared).
SELECT v.slug, count(*) AS to_close
FROM markets m JOIN venues v ON v.id = m.venue_id
WHERE m.status = 'active' AND m.close_time <= now()
GROUP BY v.slug;

-- 2. Backfill in batches of 5,000, committing after each (must run outside
-- an explicit BEGIN, which psql's default autocommit does).
DO $$
DECLARE n int;
BEGIN
    LOOP
        UPDATE markets SET status = 'closed'
        WHERE id IN (
            SELECT id FROM markets
            WHERE status = 'active' AND close_time <= now()
            ORDER BY id
            LIMIT 5000
        );
        GET DIAGNOSTICS n = ROW_COUNT;
        RAISE NOTICE 'closed % markets', n;
        EXIT WHEN n = 0;
        COMMIT;
    END LOOP;
END $$;

-- 3. Check (handoff item 3): must return 0.
SELECT count(*) FROM markets WHERE status = 'active' AND close_time <= now();
