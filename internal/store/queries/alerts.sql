-- name: InsertAlert :one
-- Create a new alert and return its ID
INSERT INTO alerts (kind, event_id, payload, net_edge)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UndispatchedAlerts :many
-- Get all alerts that haven't been sent yet
SELECT * FROM alerts 
WHERE dispatched_at IS NULL 
ORDER BY created_at ASC;

-- name: MarkDispatched :exec
-- Mark an alert as sent
UPDATE alerts 
SET dispatched_at = now() 
WHERE id = $1;
