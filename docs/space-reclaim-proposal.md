# Space reclaim proposal (handoff item 5) — needs Miracle's decision

_Drafted 2026-12-05 from read-only prod queries. Re-run the baseline query
below after items 2+3 are deployed and before choosing; the numbers should
only get better._

## Where the space is (prod, 2026-12-05 09:02 UTC, DB 534 MB, limit 500 MB)

| Table | Total | Heap | TOAST | Indexes | Live rows | Updates so far | Likely waste |
|---|---|---|---|---|---|---|---|
| markets | 435 MB | 71 MB | 359 MB | 5 MB | 46,044 | 20.1M | TOAST: live raw 174 MB + criteria 43 MB ≈ 217 MB, so **~140 MB dead/free** |
| quotes | 56 MB | 9.7 MB | 0.3 MB | **47 MB** | 103,208 | 288k (historic) | index ~10× heap: **~40 MB** index bloat from the pruned rows |
| outcomes | 30 MB | 14 MB | — | 16 MB | 92,088 | 40.1M | **~10–15 MB** from per-loop label rewrites (stopped by item 2) |

Why it does not shrink by itself: autovacuum marks dead space reusable but
never returns it to the OS. Item 2 stops new churn; it cannot give back the
~190 MB already wasted. Only a table rewrite or reindex does that.

Rough result if all three are reclaimed: **~330–350 MB** (estimate; confirm
with the query below after deploy).

## Options

| Option | What it does | Lock impact on ingestion | Cost / needs |
|---|---|---|---|
| A. `REINDEX INDEX CONCURRENTLY quotes_outcome_time_idx` | Rebuilds the bloated quotes index | None blocking: reads and inserts continue | Built-in. Needs ~5–10 MB free while building. Do this first whatever else you choose. |
| B. `pg_repack` on markets (+ outcomes) | Online table rewrite | ACCESS EXCLUSIVE only for a moment at start and end; quotes keep flowing | `CREATE EXTENSION pg_repack` (1.5.2 is available on the project, not installed) and a matching pg_repack client run from a machine (Supabase CLI or local install — a download). Needs free disk ≈ new table size (~230 MB) during the run. |
| C. `VACUUM FULL markets` (+ outcomes) | Offline table rewrite | **ACCESS EXCLUSIVE for the whole rewrite.** InsertQuote joins markets, so quote capture stops for its duration (likely minutes). Breaks invariant 1 for that window. | Built-in. Same free-disk need as B. |
| D. Supabase Pro plan | Raises the limit to 8 GB; reclaims nothing | None | $25/month (billing is yours). Removes the deadline; you can still do A+B later. |

## Recommendation

1. Deploy items 2+3, run the item 3 backfill, wait a day, re-measure.
2. **A now** (online, cheap, ~40 MB).
3. **B for markets and outcomes** if you are fine installing the extension
   and a client; otherwise **D**. Avoid C: it pauses quote capture, which is
   the one thing that must never stop.
4. Whatever you pick, check: DB < 500 MB.

Watch-out: Supabase's free tier can switch an over-limit project to
read-only, which would stop ingestion writes. The DB is already over 500 MB,
so check the project's usage page for any warning before anything else.

## Baseline query (read-only)

```sql
SELECT c.relname,
  pg_size_pretty(pg_total_relation_size(c.oid)) total,
  pg_size_pretty(pg_relation_size(c.oid)) heap,
  pg_size_pretty(coalesce(pg_total_relation_size(c.reltoastrelid),0)) toast,
  pg_size_pretty(pg_indexes_size(c.oid)) idx,
  s.n_live_tup, s.n_dead_tup, s.n_tup_upd
FROM pg_class c JOIN pg_stat_user_tables s ON s.relid = c.oid
WHERE c.relname IN ('markets','quotes','outcomes')
ORDER BY pg_total_relation_size(c.oid) DESC;
SELECT pg_size_pretty(pg_database_size(current_database()));
```
