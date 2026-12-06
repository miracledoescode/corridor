# Resolution hand-check, 2026-12-05 (item 4)

Dry run of the new FetchResolutions against the live venues for every market
past close_time in the last 7 days (exported read-only from prod at ~09:08
UTC). **Nothing was written to prod** — migration 004 is not applied.

| venue | pending | venue says resolved (single winner) | winner not one of our outcomes |
|---|---|---|---|
| kalshi | 23 | 23 | 0 |
| polymarket | 1,466 | 1,428 | 0 |

The 38 Polymarket markets not resolved yet are pending or have no single
winner; they are retried every 10 minutes while inside the 7-day window.
One Kalshi series (KXBTCY) timed out on this run and was skipped (per-series
isolation); it is retried next cycle.

## Please hand-check these 25 (random sample, seed 5)

Look each up on the venue and confirm the winner. Any wrong row is a blocker.

### Kalshi (10)

| market | title | winner | resolved_at (UTC) |
|---|---|---|---|
| KXF1RACE-LASV26-BEA | Main Race: Oliver Bearman wins — :: Haas | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-LIN | Main Race: Arvid Lindblad wins — :: Racing Bulls | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-HUL | Main Race: Nico Hulkenberg wins — :: Audi | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-COL | Main Race: Franco Colapinto wins — :: Alpine | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-CAM | Main Race: Rafael Chaves Camara wins — :: Haas | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-HAD | Main Race: Isack Hadjar wins — :: Red Bull Racing | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-NOR | Main Race: Lando Norris wins — :: McLaren | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-VER | Main Race: Max Verstappen wins — :: Red Bull Racing | Yes | 2026-11-22 14:37 |
| KXF1RACE-LASV26-BOT | Main Race: Valtteri Bottas wins — :: Cadillac | No | 2026-11-22 14:37 |
| KXF1RACE-LASV26-STR | Main Race: Lance Stroll wins — :: Aston Martin | No | 2026-11-22 14:37 |

### Polymarket (15)

| market | title | winner | resolved_at (UTC) |
|---|---|---|---|
| 7208695 | Exact Score: Any Other Score? | No | 2026-11-28 21:55 |
| 4338145 | Russia x Ukraine ceasefire agreement by November 30, 2026? | No | 2026-12-01 07:04 |
| 7504305 | Counter-Strike: Legacy vs Natus Vincere (BO3) - PGL Major Singapore Stage 3 | Natus Vincere | 2026-12-02 11:44 |
| 7434193 | Counter-Strike: Leo Team vs Spirit Academy - Map 1 Winner | Spirit Academy | 2026-11-30 17:59 |
| 7476816 | Games Total: O/U 2.5 | Under | 2026-12-01 08:19 |
| 7438708 | Will Cruzeiro EC win on 2026-12-02? | Yes | 2026-12-03 04:44 |
| 3581626 | Will Ann Kao win the next Hsinchu City Mayor election? | Yes | 2026-11-28 15:17 |
| 7372224 | Will the price of Bitcoin be between $58,000 and $60,000 on December 3? | No | 2026-12-03 17:12 |
| 7434194 | Counter-Strike: Leo Team vs Spirit Academy - Map 2 Winner | Leo Team | 2026-11-30 18:55 |
| 4232141 | Will Ra'am win fewer than 4 seats in the 2026 Knesset elections? | No | 2026-11-01 00:34 |
| 7451215 | Map Handicap: EF (-1.5) vs FlyQuest (+1.5) | FlyQuest | 2026-11-30 11:49 |
| 7217541 | Will Elon Musk post 340-359 tweets from November 24 to December 1, 2026? | No | 2026-12-01 19:01 |
| 7268605 | Exact Score: Any Other Score? | No | 2026-11-30 21:54 |
| 7372274 | Viking FK vs. Vålerenga Fotball: O/U 4.5 | Over | 2026-11-29 22:13 |
| 7441765 | Will the highest temperature in Seoul (Incheon) be 12°C on December 1? | No | 2026-12-01 15:21 |
