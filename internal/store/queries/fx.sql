-- name: UpsertFXRate :exec
-- Insert or ignore FX rates (ignoring handles the DESC index conflict target issue)
-- WHY DO NOTHING: we have a unique index on (pair, source, time DESC). sqlc doesn't support ON CONFLICT for DESC indexes well.
INSERT INTO fx_rates (time, pair, rate, source)
VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING;

-- name: LatestFXRate :one
-- Get the most recent FX rate for a pair
SELECT rate FROM fx_rates 
WHERE pair = $1 
ORDER BY time DESC 
LIMIT 1;
