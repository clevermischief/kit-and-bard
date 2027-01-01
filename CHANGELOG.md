# Changelog

All notable changes to Kit & Bard are documented in this file.

## [0.1.0] - 2027-01-01

First public release: **Players `0.1.0`** (daily driver), **Studio `0.1.0`** (preview), and **Herald API `v1`**.

### Players (`0.1.0`)

- Live player dashboard with original player illustrations, shell/jacket colors, guarded playback controls (`Play`, `Pause`, `Resume`, `Stop`, `Previous`, `Next`, seek, one-step volume with day/night limit display, sleep timer, `Pause all`), and fresh-state confirmation.
- Per-player hardware settings: day/night volume limits, day/night start times, alarms, alarm copy across players with duplicate/overlap checks, and one-level Undo backed by private local snapshots.
- Card library with local search (including cached chapter/track titles), filters, Shuffle, pins, notes, version/series grouping, local archiving, gift embargoes, WebP cover tiles, and card scanning by photo or NFC tag.
- 24/7 observed Listening History with daily totals, finished-card tracking, listener profiles (`Who listened`), per-player history pause, configurable retention (default 365 days), CSV export, and In review share cards.
- Passive battery history and charge/discharge forecasts on player pages and Activity › Battery.
- Bedtime and daytime routines with volume ramps, stream pre-flight alerts, SQLite-persisted active runs across restarts, and child-choice override by default.
- Shared card bookmarks (`Remember listening position`) with Continue and Start over across players.
- Scoped API keys, tablet Jukebox pages (`/jukebox/<key>`), Command log, and the interactive Herald API `v1` OpenAPI reference (`/docs/api.html`).
- Status page with phone/server connectivity tracks and configurable alert channels (`ntfy`, webhooks, Apprise, Web Push).

### Studio (`0.1.0` Preview)

- Review new card titles before adding them. After publication the dashboard refreshes its Library. Retry a failed sync without publishing again.
- Phone-first MYO Card Builder: drafts, covers, and Pixel Lab work without signing in; sign in to Studio in Settings to upload audio or publish cards.
- Audio preparation for long or oversized files (splitting/converting with bundled FFmpeg), browser microphone recording (over HTTPS), URL fetching, title tidying, chapter ordering, and published-card revision history with selective field restore.
- Single-layer 16×16 Pixel Lab (crop, background removal, repair brushes, subject fitting, colour simplification, animated GIFs) and Cover Editor (multi-photo layouts, shapes, colors, series badges, text).
- Local Studio working file reuse (disable with `STUDIO_MEDIA=off`) and Connected home audio services.

### Both / Shared

- The application and its interface translations use AGPL-3.0-only. Standalone guides use CC BY 4.0.
- Run `kitandbard --version` to check the application build. Optional weekly check-ins are off by default.
- Module selection via `APP_MODULES=players,studio` (default), `players`, or `studio`, with a dedicated Studio-only setup guide.
- Local administrator login (`AUTH_MODE=admin`, default in public Compose) with one-time startup claim code, session listing/revocation, password change, and offline operator password recovery, plus trusted-LAN `AUTH_MODE=none` (fail-closed in production or on public IP literals).
- Plain LAN HTTP browser support when `PUBLIC_URL` is configured explicitly to a private-LAN HTTP origin (using paste-back Yoto OAuth callback), alongside proxied HTTPS origins and `PUBLIC_ALIASES`.
- Privacy & Data Management: **Settings › Privacy and your data** (live counts, retention, outbound destinations, pre-sign-in sheet), **Settings › Delete and reset** (selective delete for Listening History/Battery/Cover cache, Forget a player, local per-module Yoto disconnect with callback fencing, and typed-phrase Yoto-data reset + offline `kitandbard reset-data` CLI keeping local Kit & Bard accounts).
- Plain ZIP and encrypted 7z (`7zz`) Settings backups, portable JSON instance export, sanitized plain-text Support summary, and About card with build version and corresponding source link.
- The About card links to the license and copyright notice of Kit & Bard, and to the license texts of the Go modules, npm packages and Rust standard library the app is built from. The app serves them under `/legal/`.
- Multi-arch Linux container packaging (`linux/amd64` and `linux/arm64`) for `ghcr.io/clevermischief/kit-and-bard` and Docker Hub (`docker.io/clevermischief/kit-and-bard`). The `linux/arm64` image is alpha: it is built and smoke-tested under emulation only, and this release image has not been run on ARM64 hardware.
- Signed releases: the release key signs the source archive and the helper sources and endorses the image signing key and the release record, and Cosign signs the image. [INSTALL.md](INSTALL.md) gives the steps to verify a release, with the signers file from the [release signing key page](https://kitandbard.com/release-key/).
- The image's FFmpeg and 7-Zip come from SHA-256-pinned inputs, with their licence texts and notices under `/usr/local/share/`. Each release includes `helper-sources.zip` with their source and the source of the image's certificate authority list, and the image records that archive's SHA-256. The image also holds the license and notice of Kit & Bard under `/usr/local/share/kitandbard/`.

### Known limits

- The `linux/arm64` image is alpha: it is built and smoke-tested under emulation only, and this release image has not been run on ARM64 hardware.
- Studio is a preview. Players is the part tested for daily use.
- The image signature has no entry in a public transparency log and no trusted timestamp.
- This release has no software bill of materials. [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) lists the third-party parts.

### Upgrade & compatibility notes

- **Hardware targeted by this release:** Yoto Player (3rd Gen, `v3`) and Yoto Mini (`mini`, `minie`). Gen 2 and other models remain unverified.
- **Static builds from source:** `CGO_ENABLED=0` builds require `-tags nodynamic`.
- **Rollback.** Keep the previous image digest. Before starting a restored volume, follow the recovery instructions in the operations guide and review retained API keys and Jukebox links.
- **Backups before upgrading:** Create a Settings backup and a stopped copy of `DATA_DIR` before upgrading. After restoring any backup, sign in to Yoto fresh rather than replaying an earlier OAuth refresh token.
- **Upstream Yoto token revocation:** Local Disconnect forgets saved credentials on this server without deleting local household data; automatic revocation at Yoto remains deferred pending live verification.
