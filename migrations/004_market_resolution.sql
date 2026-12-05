-- +goose Up
-- WHY: Phase 1 needs every market's final result so the agent can be scored
-- (handoff item 4). Fields and their venue sources: docs/resolution-fields.md.
-- resolved_at NULL = not resolved yet. Both nullable with no default, so the
-- ALTER is a metadata-only change (no table rewrite, no TOAST growth); the FK
-- check scans an all-NULL column, which is fast.
--
-- APPLY BY HAND, WITH APPROVAL, BEFORE DEPLOYING the code that uses it:
-- corridord runs pending migrations at startup and exits if one fails, so a
-- lock timeout at boot would stop ingestion. Applied first, boot finds
-- nothing to do. Use the direct/session connection, not the :6543
-- transaction pooler (goose's CLI uses prepared statements).
--
-- WHY lock_timeout: ADD COLUMN needs ACCESS EXCLUSIVE on markets, and while
-- it waits in the lock queue it blocks InsertQuote (which joins markets).
-- SET LOCAL keeps it to goose's per-migration transaction.
SET LOCAL lock_timeout = '3s';
ALTER TABLE markets
    ADD COLUMN IF NOT EXISTS resolved_outcome_id BIGINT REFERENCES outcomes(id),
    ADD COLUMN IF NOT EXISTS resolved_at         TIMESTAMPTZ;

-- +goose Down
-- Drops recorded resolutions. Never run on prod without a backup.
ALTER TABLE markets
    DROP COLUMN IF EXISTS resolved_at,
    DROP COLUMN IF EXISTS resolved_outcome_id;
