-- +goose Up
-- WHY: Phase 1 needs every market's final result so the agent can be scored
-- (handoff item 4). Fields and their venue sources: docs/resolution-fields.md.
-- resolved_at NULL = not resolved yet. Both nullable with no default, so the
-- ADD COLUMNs are metadata-only (no table rewrite, no TOAST growth).
-- WHY the FK is NOT VALID: an inline REFERENCES would scan every markets row
-- while holding ACCESS EXCLUSIVE (blocking InsertQuote). NOT VALID skips that
-- scan but still enforces the FK on every new write; existing rows are all
-- NULL, so there is nothing to validate.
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
    ADD COLUMN IF NOT EXISTS resolved_outcome_id BIGINT,
    ADD COLUMN IF NOT EXISTS resolved_at         TIMESTAMPTZ;
ALTER TABLE markets
    ADD CONSTRAINT markets_resolved_outcome_id_fkey
    FOREIGN KEY (resolved_outcome_id) REFERENCES outcomes(id) NOT VALID;

-- +goose Down
-- Drops recorded resolutions. Never run on prod without a backup.
ALTER TABLE markets
    DROP CONSTRAINT IF EXISTS markets_resolved_outcome_id_fkey,
    DROP COLUMN IF EXISTS resolved_at,
    DROP COLUMN IF EXISTS resolved_outcome_id;
