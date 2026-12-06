# Handoff: wrap-up (pause Corridor)

Saved verbatim from Miracle's instruction, 2026-12-06.

---

Corridor is being paused, not archived: I'm not trading prediction markets, but the repo stays public as my largest Go project. Goal: leave it clean, honest and impressive to a reader in 2 minutes, with nothing running and no data lost.

First save this message as docs/handoff-wrapup.md and log D12 (prediction markets dropped, Corridor paused), D13 (agent plan Phases 2–5 cancelled) and D14 (repo stays public, README becomes a case study) in docs/progress.md. Then, in order, test-first where code is involved, committing locally after each item:

1. Scan the full git history for secrets before anything else (ask before installing a scanner). Any hit: stop and tell me.
2. Merge phase1-resolutions and development into main. All tests green. Don't delete branches without asking.
3. Move docs/PLAN.md, docs/handoff-*.md and docs/sprints/ to docs/archive/, each with a "superseded: paused 2026-12-05" banner. Set CLAUDE.md/AGENTS.md "Current phase" to: Paused, no new features.
4. Get real numbers from the live DB using only BEGIN READ ONLY; …; COMMIT; (never a plain SET, see RUNBOOK): markets per venue, quote rows, resolutions, EXACT matches, date range. Use exact values, never estimates.
5. Rewrite README.md as a case study: a one-line summary; a status line saying "Paused Dec 2026" and why, honestly; a Mermaid architecture diagram; engineering decisions with a WHY each (venue isolation, raw JSONB, idempotent upserts, NUMERIC prices, quotes as price changes, pooler in simple-protocol mode, keyless Kalshi host, embeddings + LLM + human-review matching); "incidents and lessons" (the 47h parlay crash, retention pruning history, the read-only SET leak); the numbers from step 4; stack; how to run it; project layout; and a short honest note on how it was built (draft it, I'll approve the wording).
6. Polish: check the LICENSE and .gitignore, remove stray files, and suggest a GitHub description and topics for me to paste.
7. Ask me first, then run make backup to /backups, verify the backup opens, then make down. Give me the Supabase options; I decide.

Stop and ask before: stopping corridord, deleting anything, any DB write, Supabase settings, new tools. Never push; I'll push after reviewing. Finish with a For Miracle list.
