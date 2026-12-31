# Privacy and your data

This page explains what a self-hosted
Kit & Bard installation keeps on your computer, what leaves your network, and
how you can inspect or delete it.

## Who holds your data

You do. Kit & Bard runs on a computer or home server you choose. There is no
Kit & Bard hosting account, no cloud sync owned by the project, and no access
for the project's authors to your household's players, cards, or listening
history.

## What stays on your installation

- **Sign-in and local access:** If administrator sign-in is turned on, Kit &
  Bard stores your local administrator account and active browser sessions. It
  also stores encrypted Yoto sign-in credentials for the Players and Studio
  modules you link. Protect your data directory, `master.key`, and backups.
- **Players and household activity:** When the Players module is on, Kit & Bard
  can keep player names and settings, live status, battery readings, routines,
  listening history, saved places (bookmarks), alert channels, command logs,
  API keys, and jukebox links. Listener profiles can attach a chosen name to a
  play, and someone using an authorized jukebox may pick a listener.
  Detailed plays default to 365 days. Daily totals and finished cards have
  a separate setting that defaults to 1,095 days. Deleting all history
  removes both. A single-player deletion leaves household-wide finished
  card records that cannot be attributed to an individual player.
- **Library and Studio:** Your library keeps card details, cached cover art,
  notes, and ratings. Studio keeps card drafts, drawings, covers, and upload
  references. By default, self-hosted Studio also keeps working originals
  (audio, recordings, and pictures) for reuse; you can pause saving or set a
  storage limit in Settings, or turn working file storage off with
  `STUDIO_MEDIA=off`. Turning off new saves does not delete earlier files.
- **Your browser:** Browsers store local display preferences (theme, text size,
  language), cached app assets, and your session cookie. Camera, microphone,
  and file access are used only when you open a feature that asks for them. In
  no-login mode (`AUTH_MODE=none`), anyone who can reach the dashboard has
  administrator access—keep it on your private network.

## Who this server talks to

- **Yoto:** Linking your Yoto account sends sign-in requests to Yoto. Library
  sync, player commands, hardware settings, and publishing Studio cards talk to
  Yoto's services. Audio and images you upload for cards are stored by Yoto;
  treat Yoto's copy and your local working files as separate copies.
- **Alerts and external tools you configure:** Alert channels (ntfy, webhooks,
  Apprise, or browser push) receive the alert text and player names you choose
  to send. Connected services you add in Studio receive the requests you trigger,
  plus playback reports only if you opt in. Checking or importing a stream URL
  contacts its host, and running Status diagnostics contacts the network and DNS
  checks you configure. Those services can see your network address.
- **Opt-in anonymous weekly check-in (off by default):** Kit & Bard makes zero
  telemetry or heartbeat requests unless you explicitly turn on the weekly
  check-in in **Settings › Server** (or during setup). If you opt in, your
  server sends five fields once a week to `checkin.kitandbard.com`:
  1. `install_id` — a random UUIDv4 generated only after you opt in (never
     derived from hostnames, MAC addresses, server keys, or Yoto accounts).
  2. `version` — the Kit & Bard release version (e.g. `0.1.0`).
  3. `modules` — which modules are enabled (`players`, `studio`) and their
     versions.
  4. `arch` — the CPU architecture (e.g. `amd64`, `arm64`).
  5. `origin_mode` — whether you reach the server over `loopback`, `lan_http`,
     or `https`.

  The message contains no network address, hostname, account, player,
  card or listening data. The hosting provider sees the network address
  during connection. The receiver records no IP addresses or browser
  identifiers in its database. Settings shows the exact last message and
  when it was sent. You can inspect the
  [receiver source](https://github.com/clevermischief/kit-and-bard-checkin).

  The receiver stops counting an installation as active after eight weeks
  of silence and schedules expired IDs for hourly cleanup. Weekly counts
  without installation IDs remain. Turning off check-ins clears your local
  ID immediately and requests deletion at the receiver. If that request
  fails, the previous ID expires normally. Provider recovery copies and
  infrastructure logs can have separate retention periods.
  Set `CHECKIN_URL=off` to disable the feature entirely. New Settings backups
  exclude consent and the ID. Opt in again after a restore if you wish.

## Children's privacy

Kit & Bard is built for parents and caregivers. Children's listening history
stays on your server and is never used for advertising, profiling, or
cross-household recommendations. Translation catalogs ship with the app and use
synthetic examples only—no household data is ever needed to translate Kit &
Bard.

## Inspecting, keeping, and deleting your data

History retention defaults to 365 days and can be changed in **Settings ›
Server** (or with `HISTORY_RETENTION_DAYS`). Battery logs, Studio working files,
exports, and backups have separate lifetimes.

In **Settings › Privacy and your data** you can see live counts of what this
install holds. In **Settings › Delete and reset** you can:

- **Delete one kind of data:** Remove listening history (all or one player),
  the battery log (all or one player), or the cover cache (which refills from
  Yoto when needed). Deleting local data does not erase copies you already
  exported, uploaded, or backed up.
- **Forget a player:** Remove one player's preferences, listening history,
  battery log, saved places, settings undo copies, and links to listeners,
  routines, and API keys. Remove the player in the Yoto app first so it does
  not reappear on the next sync.
- **Disconnect Yoto account:** Forget the saved Players or Studio sign-in on
  this server while keeping your household notes, history, and drafts.
  Disconnecting does not delete your Yoto library or player settings. Automatic
  token revocation at Yoto is not yet available; check your Yoto account or
  contact Yoto support if access must be revoked on Yoto's side as well.
- **Reset Yoto data:** Clear every Yoto sign-in and all household and Studio
  data on this server after typing the confirmation phrase, while keeping your
  local Kit & Bard administrator account, sessions, access mode, check-in
  preference, and server key. You can also run `kitandbard reset-data` offline
  with the same confirmation phrase. Studio removes original files that
  match its index in the configured folder. Unlisted files, older media
  locations and separate backups require your own review.

Ask your household or installation administrator about local backups and access.
Keep diagnostic reports private and review them before sharing. To report a
security problem, follow [SECURITY.md](SECURITY.md).
