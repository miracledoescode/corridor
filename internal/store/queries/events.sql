-- name: SearchEvents :many
-- Full text search over event titles
-- WHY ILIKE: Postgres native search is good enough for now.
SELECT id, canonical_title, category 
FROM events 
WHERE canonical_title ILIKE '%' || $1 || '%' 
LIMIT 20;

-- name: EventWithMarkets :many
-- Get event details, markets, and latest quotes per outcome for /event bot command
SELECT 
    e.id AS event_id,
    e.canonical_title,
    e.category,
    m.id AS market_id,
    v.slug AS venue_slug,
    m.title AS market_title,
    m.status AS market_status,
    o.id AS outcome_id,
    o.label AS outcome_label,
    q.bid,
    q.ask,
    q.last
FROM events e
JOIN markets m ON e.id = m.event_id
JOIN venues v ON m.venue_id = v.id
JOIN outcomes o ON m.id = o.market_id
LEFT JOIN LATERAL (
    SELECT bid, ask, last 
    FROM quotes 
    WHERE quotes.outcome_id = o.id 
    ORDER BY time DESC 
    LIMIT 1
) q ON true
WHERE e.id = $1;
