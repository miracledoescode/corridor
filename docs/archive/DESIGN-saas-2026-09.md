# Corridor — Open-Source SaaS Design Doc

**Author:** miracledoescode
**Date:** 2026-09-11
**Status:** Draft — ready for build

---

## 1. One-line thesis

Corridor is the data layer for cross-venue prediction market comparison:
open-source code, proprietary dataset, paid real-time alerts.

---

## 2. Why open-source SaaS works here

The moat is the **continuously-accruing odds-history database**, not the code.
Nobody can backfill 850K+ quotes of historical data. This means:

| Open-sourcing the code... | ...strengthens the business because... |
|---|---|
| Builds trust | Prediction market users are crypto-adjacent; they verify before they trust |
| Attracts contributors | New venue adapters (Bayse, PredictIt, Metaculus) from the community |
| Deepens the data moat | More adapters → more coverage → more value in the hosted dataset |
| Reduces support burden | Self-hosters handle their own infra; you sell the hosted data |

**The code is commodifiable. The data is not.**

---

## 3. Product tiers

| Tier | Price | What they get | Monetization lever |
|---|---|---|---|
| **Open source** | Free | Full codebase — run your own Corridor | Community / trust / SEO |
| **Free channel** | $0 | Web dashboard + 2–3 delayed/watermarked alerts daily | Acquisition funnel |
| **Pro** | $20–30/mo | Real-time Telegram alerts, full REST API, historical data export | Revenue |
| **Quant** (later) | $100–200/mo | Bulk historical data API, WebSocket live feed, SLA | Revenue at scale |

### Why this pricing

- **$20–30/mo Pro** is the "no-brainer" tier for active bettors. A single arb
  found per month pays for a year of the subscription. Low enough to convert
  friends-of-friends, high enough to sustain infra costs.
- **Free channel** exists to prove value. Delayed alerts are still useful for
  learning; watermarked screenshots spread virally in Telegram groups.
- **Quant tier** comes later when API demand validates it. Don't build auth +
  rate limiting + usage metering until someone asks.

---

## 4. Target customer: the active cross-venue bettor

**Who they are:** People in prediction market / crypto communities who trade
actively across multiple venues. They're in Telegram groups, they share
screenshots of bets, they care about edge.

**What they do today without Corridor:** Manually check multiple sites. Share
finds in group chats. Use spreadsheets or mental math for arb detection. Some
use expensive institutional tools not designed for prediction markets.

**What Corridor gives them:** A Telegram bot that pushes:
```
🔀 ARB: Will BTC hit $100K by Dec 2026?
   Polymarket YES  @0.42  │  Kalshi NO  @0.55
   Net edge: 3.0%  │  Size: ~$2,400
   🔗 poly.market/xxx  │  kalshi.com/yyy
   corridor.app • 14:32 UTC
```

**The screenshot test:** Every alert must be screenshot-ready — terse, numeric,
watermarked. When a user screenshots this into their group chat, Corridor's
brand travels with it. This is the primary acquisition channel.

---

## 5. Build phases (updated from AGENTS.md)

### Phase 2 — Matching engine ← CURRENT, finish first
**Goal:** Fill `markets.event_id` and `market_matches` with verified cross-venue
pairs.

**Pipeline:** embed → LLM confirm → resolution diff → human review CLI

**Acceptance:** World Cup markets across all venues matched; zero false EXACTs
in a manual spot-check of 30; `run_match.py` is cron-safe.

**Status:** Pipeline code exists and runs. Needs validation against acceptance
criteria and a production cron schedule.

---

### Phase 3 — Spread engine + Telegram alerts ← THE PRODUCT
**Goal:** For every EXACT match, compute cross-venue spread net of fees and FX.
Push arb alerts to Telegram.

#### 3a. Spread engine (`internal/spread/`)

- For every EXACT-confidence match in `market_matches`:
  - Fetch latest quotes for both sides
  - Apply venue fee models from `venues.fee_model`
  - Apply FX conversion via `fx_rates` (₦ via USDNGN_PARALLEL)
  - Arb = YES@A + NO@B < 1.00 net of fees
  - Compute executable size from `liquidity` field — never advertise bigger
    than the book supports
  - Write to `alerts` table

#### 3b. FX job (`internal/spread/fx.go`)

- Poll exchange P2P USDT/NGN mid-rate → `fx_rates` table
- Every 10 minutes
- Source: configurable (Binance P2P, Bybit P2P, or manual override)

#### 3c. Telegram bot (`internal/notify/`)

- **Library:** telebot v4 (Go)
- **Free channel:** Broadcast 2–3 delayed/watermarked spreads daily to a
  public Telegram channel
- **Pro tier:** Instant alerts to whitelisted chat IDs
  - Phase 1 auth: hardcoded list of chat IDs in `.env`
  - Phase 2 auth: `/subscribe` command + Lemonsqueezy/Stripe webhook
- **Commands:**
  - `/event <query>` — search events, print side-by-side odds table
  - `/status` — venue health, last poll times
  - `/subscribe` — payment link (Pro)
- **Dispatch policy:** Alert dispatched BEFORE any human sees it. Log
  `dispatched_at` first, then send. Front-running policy is product law.

**Acceptance:** A real spread alert lands in the founder's Telegram with venue,
prices, net edge, executable size, and direct links.

---

### Phase 4 — Web dashboard (free tier funnel)

- Static page on Cloudflare Pages
- Hits `GET /v1/events` and `GET /v1/quotes` (add CORS + 30s cache headers)
- htmx + Tailwind CDN, no build step
- One screen: search box, table of events sorted by spread, the "corridor" gap
  rendered as a shaded bar between venue prices, 7-day sparkline per event
- No login. Every row screenshot-ready: clean numbers, venue logos, timestamp,
  `corridor.app` watermark
- **Purpose:** SEO + social proof + free-tier acquisition. Links to Telegram bot
  for Pro.

---

### Phase 5 — API + auth (quant tier)

- Supabase Auth for API key generation
- Rate limiting per tier (free: 100 req/day, Pro: 10K, Quant: 100K)
- Endpoints: `GET /v1/events`, `GET /v1/quotes/:event_id`, `GET /v1/spreads`,
  `GET /v1/history/:market_id`
- Historical data export: CSV/JSON download for date ranges
- Usage metering for billing
- **Build this only when someone asks for it.**

---

## 6. Revenue model

### Unit economics (target)

| Metric | Target |
|---|---|
| Infra cost | <$50/mo (Supabase Pro $25 + VPS $15 + domain $10) |
| Pro subscribers to break even | 2–3 |
| Pro subscribers for ramen profitable | 10 |
| Target by month 3 after launch | 5 Pro subscribers |

### Payment infrastructure

- **Phase 1:** Manual. Friends pay via crypto or bank transfer. You toggle their
  chat ID in `.env`.
- **Phase 2:** Lemonsqueezy for credit card / crypto payments. `/subscribe`
  command in Telegram bot returns a payment link. Webhook updates the
  subscriber list.
- **Phase 3:** Stripe for recurring billing, customer portal, usage-based
  pricing for Quant tier.

**Rule:** Don't build payment infra before you have paying users. Manual
onboarding for the first 10.

---

## 7. Open-source strategy

### Repository structure

The repository stays monolithic. Everything is MIT-licensed. There is no
"community edition" vs "enterprise edition" split. The hosted data is the
product.

```
corridor/                    ← all MIT, all public
├── cmd/corridord/           ← single binary
├── internal/
│   ├── ingest/              ← venue adapters (community can contribute)
│   ├── spread/              ← arb math (open — let people verify)
│   ├── notify/              ← Telegram dispatch (open)
│   └── api/                 ← REST API (open)
├── match/                   ← Python matching pipeline (open)
├── web/                     ← static frontend (open)
└── ops/                     ← deploy scripts (open)
```

### What's NOT in the repo

- The live database (the moat)
- API keys and secrets (`.env`)
- Subscriber list
- The hosted instance's uptime and operational care

### Community contribution model

1. **Venue adapters** are the highest-leverage contribution. Each adapter
   follows the `Adapter` interface — `FetchMarkets` / `FetchQuotes` / `Health` /
   `Slug`. A contributor adds a venue, Corridor's hosted dataset gets richer.
2. **CONTRIBUTING.md** with: adapter template, testing guide, PR checklist.
3. **Good first issues:** labeled clearly, scoped to one file.
4. **No CLA.** MIT is MIT.

---

## 8. Geographic wedge: Nigeria + Bayse

When Bayse is added (Phase 1 venue expansion):

- Cross-border arb: compare USD-denominated Polymarket/Kalshi odds against
  NGN-denominated Bayse odds
- FX edge: the ₦ parallel rate creates spreads that don't exist in USD-only
  comparisons
- **This is a wedge nobody else is building for.** US-focused tools can't
  serve this market because they don't track NGN venues or parallel rates.

The FX job in Phase 3b (USDNGN_PARALLEL polling) is the infrastructure for
this. Build it early, even before Bayse integration, so the rate history accrues.

---

## 9. Go-to-market (first 90 days)

| Week | Action |
|---|---|
| 1–2 | Finish Phase 2 matching validation. Ship Phase 3a spread engine. |
| 3–4 | Ship Phase 3c Telegram bot. Run it privately for yourself for 1 week. |
| 5–6 | Invite 5 friends to the free channel. Observe what they screenshot/share. |
| 7–8 | Based on feedback, add Pro tier (real-time, undelayed). Charge $20/mo. |
| 9–10 | Ship Phase 4 web dashboard. Post to Hacker News, prediction market subreddits. |
| 11–12 | Iterate on alert quality. Target 5 Pro subscribers. |

### Distribution channels (ranked by expected ROI)

1. **Personal network** — the friends you mentioned. Invite-only Telegram group.
2. **Screenshot virality** — watermarked alerts spread through Telegram/Discord
   prediction market groups organically.
3. **Hacker News** — "Show HN: I built Google Flights for prediction markets
   (open source)" — the technical angle plays well.
4. **Reddit** — r/polymarket, r/kalshi, r/predictionmarkets
5. **Twitter/X** — prediction market community is active here
6. **SEO** — Phase 4 web captures "polymarket vs kalshi odds" searches

---

## 10. Risks and mitigations

| Risk | Severity | Mitigation |
|---|---|---|
| Venue API changes / rate limiting | High | Adapter isolation + backoff already built; raw JSONB allows re-normalization |
| False EXACT matches → fake arb alerts | Critical | Safety property: demote when unsure. Human review before EXACT. Never auto-promote. |
| Competitors with more resources | Medium | Data moat (can't backfill history) + Nigeria/NGN wedge + open-source trust |
| Regulatory risk (gambling association) | Medium | No custody, no execution, no bets. Pure data layer. Clear disclaimers. |
| Supabase free tier limits | Low | Retention pruning already built. Upgrade to Pro ($25/mo) when revenue covers it. |
| Ingestion downtime | Critical | Prime directive. Always-on host is the #1 ops priority. |

---

## 11. Success metrics

| Metric | Phase 3 target | Phase 4 target |
|---|---|---|
| Alerts dispatched per day | 5–10 | 20–50 |
| True positive rate (arb actually exists) | >95% | >98% |
| Time from quote → alert | <30s | <10s |
| Pro subscribers | 1–3 (friends) | 5–10 |
| MRR | $20–90 | $100–300 |
| GitHub stars | — | 100+ |

---

## 12. What to build RIGHT NOW

**Priority 1:** Validate Phase 2 acceptance criteria (matching pipeline).
**Priority 2:** Build Phase 3a (spread engine) + 3c (Telegram bot MVP).
**Priority 3:** Get `corridord` on an always-on host.

See the implementation plan below for the detailed file tree and build order.
