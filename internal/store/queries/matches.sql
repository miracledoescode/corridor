-- name: ExactMatchesForSpreads :many
-- Fetch exact matches and their nested details (markets, venues, outcomes) for spread engine.
-- WHY: We cartesian join outcomes_a and outcomes_b here, and group them in Go to avoid n+1 queries.
SELECT 
    mm.id AS match_id,
    m_a.event_id AS event_id,
    m_a.id AS a_market_id,
    v_a.slug AS a_venue_slug,
    m_a.venue_market_id AS a_venue_market_id,
    m_a.title AS a_title,
    o_a.id AS a_outcome_id,
    o_a.venue_outcome_id AS a_venue_outcome_id,
    o_a.label AS a_label,
    m_b.id AS b_market_id,
    v_b.slug AS b_venue_slug,
    m_b.venue_market_id AS b_venue_market_id,
    m_b.title AS b_title,
    o_b.id AS b_outcome_id,
    o_b.venue_outcome_id AS b_venue_outcome_id,
    o_b.label AS b_label
FROM market_matches mm
JOIN markets m_a ON mm.market_a = m_a.id
JOIN venues v_a ON m_a.venue_id = v_a.id
JOIN outcomes o_a ON m_a.id = o_a.market_id
JOIN markets m_b ON mm.market_b = m_b.id
JOIN venues v_b ON m_b.venue_id = v_b.id
JOIN outcomes o_b ON m_b.id = o_b.market_id
WHERE mm.confidence = 'EXACT' AND mm.reviewed_by_human = true;

-- name: MatchesByEvent :many
-- Find matches for a specific event
SELECT * FROM market_matches 
WHERE market_a IN (SELECT id FROM markets WHERE markets.event_id = $1)
   OR market_b IN (SELECT id FROM markets WHERE markets.event_id = $1);
