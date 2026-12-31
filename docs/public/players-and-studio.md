# Players & Studio guide

The `0.1.0-rc.1` candidate includes **Players `0.1.0`** as the daily-driver home dashboard and **Studio `0.1.0`** as a preview card-making workspace.

## Players `0.1.0` (daily driver)

- **Live player dashboard:** view each player's connection state, battery, volume, day/night volume limit, active card, chapter/track progress, and shell/jacket illustration. Controls (`Play`, `Pause`, `Resume`, `Stop`, `Previous`, `Next`, seek, one-step volume, sleep timer, and `Pause all`) use fresh-state guards and wait for player confirmation instead of guessing.
- **Hardware settings:** view and edit per-player day/night volume limits, day/night start times, and alarms, copy alarms across players with duplicate/overlap checks, and undo the last confirmed change from private local snapshots.
- **Card library:** browse, search (titles, authors, series, descriptions, and cached chapter/track titles), filter, shuffle, pin favourites, add private notes, group alternate versions and series, archive locally, and hold gift cards out of everyday browsing and Jukeboxes until released or played.
- **Observed Activity & Battery:** 24/7 listening history while the server runs, daily totals, finished-card tracking, listener attribution (`Who listened`), CSV export, per-player history pause, configurable retention (default 365 days), and battery history with charge/discharge forecasts.
- **Routines:** scheduled bedtime and daytime routines with volume ramps, stream pre-flight alerts, SQLite-persisted active state across restarts, and **child-choice override** (physical card or button presses win over automation by default).
- **Shared card bookmarks:** enable **Remember listening position** on story cards to continue where a card left off across players.
- **Jukeboxes & Herald API (`v1`):** create scoped API keys in **Settings › API keys** for kid-friendly tablet Jukebox pages (`/jukebox/<key>`), Home Assistant, Node-RED, scripts, or speaker bridges. View `/docs/api.html` on your instance for the interactive Herald API v1 OpenAPI reference, and audit every command in **Settings › Command log**.

### Hardware compatibility and known limits

| Model | Status in `0.1.0` | Notes |
| :-- | :-- | :-- |
| Yoto Player (3rd Generation, `v3`) | Verified | Playback, volume limits, alarms, sleep timer, and night-light controls supported. |
| Yoto Mini (`mini`, `minie`) | Verified | Playback, volume limits, alarms, and sleep timer supported. Night-light controls are intentionally omitted (Mini has no night light). |
| Yoto Player (2nd Gen) & other models | Unverified | Not yet hardware-tested; unknown capabilities remain guarded. |

- **Offline listening:** Kit & Bard observes playback while players are connected to Yoto MQTT; offline plays are not retroactively imported.
- **Physical card linking:** linking a published MYO card onto a blank physical card still uses the official Yoto mobile app.

## Studio `0.1.0` (preview)

Studio is a phone-first Make-Your-Own workspace. Drafts, cover designs, and Pixel Lab work right away before signing in to Studio; sign in under **Settings › Account** when you are ready to upload audio or publish cards to your Yoto account.

- **MYO Card Builder:** upload audio files, record directly from the browser microphone (over HTTPS), prepare long or oversized files (splitting/converting with bundled FFmpeg), tidy titles, reorder chapters, pick chapter icons, and publish or update cards with compressed revision history and selective field restore.
- **Adding a new card.** Review the titles and confirm, or cancel to keep editing. Choosing **Add the card when its audio is ready** confirms the draft in advance. Players refreshes the dashboard Library after publication. If the refresh fails, use **Sync library**. The card is already saved. Gift holds still apply.
- **Pixel Lab:** single-layer 16×16 pixel icon editor with crop window, background removal, repair brushes, subject fitting, color simplification, and animated GIF support.
- **Cover Editor:** design custom covers with up to nine photos/layouts, shapes, colors, series ribbons/numbers, and text kept editable locally on the server.
- **Studio working files:** by default, self-hosted installs save working audio and picture originals locally so you can reuse or re-edit them. Operators can turn this off with `STUDIO_MEDIA=off` (existing drafts still keep Yoto's `yoto:#<sha256>` references and formats).
- **Connected services:** connect a household audio catalog service in **Settings › Connected services** to browse titles, add stream chapters, copy permitted audio into MYO cards, or opt into playback reports.
