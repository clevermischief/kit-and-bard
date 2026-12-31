# How Kit & Bard works

![Browser, server, local storage, and the two Yoto workflows](architecture.svg)

## Browser and server

The Svelte application runs in the browser. The Go executable embeds its production assets, serves the dashboard and JSON API, and delivers updates with server-sent events. The server checks the request origin and host even when dashboard sign-in is disabled.

The administrator session protects access to this installation. Each enabled workspace connects to one household’s Yoto account through a separate OAuth grant. A Jukebox link or scoped Herald API key provides access to a limited set of operations. The interactive Herald API v1 reference is at `/docs/api.html` on a running instance.

## Players

Players uses HTTPS for library and configuration requests and a separate MQTT connection over secure WebSockets for each player. When you select a card, the server sends a command and listens for the player’s response. The dashboard shows observed playback. Physical choices take priority over automation by default. Active routines survive a restart.

## Studio

Studio saves editable drafts locally. When you publish, Studio uploads audio to Yoto and records the returned media references and formats. It can also keep working copies of audio and images for reuse. Set `STUDIO_MEDIA=off` to disable that storage. Studio can run without Players and does not request device permissions.

A connected home service can offer a [media catalog](docs/contracts/media-catalog/v1.md) and [original files](docs/contracts/media-catalog/files.md). [Playback sessions](docs/contracts/playback-sessions/v1.md) and opt-in [listening reports](docs/contracts/listening-reports/README.md) use separate grants. These profiles use major version 1. See the [integration guide](docs/contracts/GUIDE.md) for request examples.

## Storage and recovery

SQLite stores accounts, library metadata, player state, and Studio drafts. In the combined installation the workspaces share a library cache. The data volume also holds media, cached images, and the master key used to protect credentials. Keep a stopped copy of the complete volume before upgrades.

Read [Privacy](PRIVACY.md) for data flows and retention, [Operations](docs/public/operations.md) for recovery, and [Development](docs/public/development.md) to build the server and browser application.
