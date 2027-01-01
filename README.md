# Kit & Bard

Manage Yoto players and make cards from a browser on your home network. **Players** shows what’s playing, controls playback, and manages your library and routines. **Studio** lets you arrange audio, draw icons, and publish Make Your Own cards.

Release **0.1.0** includes Players, a preview of Studio, and Herald API v1. Hardware testing covers the third-generation Yoto Player and Yoto Mini (`mini` and `minie`).

## Run it locally

With Docker and Docker Compose installed, run these commands from a fresh source checkout in a POSIX shell. The first build downloads dependencies. Choose a new installation folder and keep it for future starts.

```sh
docker build -f deploy/Dockerfile.release --build-arg KB_VERSION=0.1.0 -t kitandbard:0.1.0 .
mkdir kitandbard-local
cp deploy/public/compose.yaml kitandbard-local/
cd kitandbard-local
printf 'KB_IMAGE=kitandbard:0.1.0\n' > .env
docker compose up -d
docker compose logs kitandbard
```

Open [localhost:8080](http://localhost:8080) on this computer. Use the one-time code in the logs to create the administrator account. Keep the logs private.

You can start a Studio draft immediately. To control a player or publish a card, [connect each workspace to your Yoto account](INSTALL.md#connect-a-yoto-account) using Kit & Bard’s built-in official Yoto apps (via the static browser-only relay at `https://auth.kitandbard.com/callback`), or override them with your own Yoto developer client ID in Docker Compose or **Settings › Account**. No Kit & Bard account is required outside your installation.

![Use a browser to open Players or Studio on your server. The server saves household data locally and connects to Yoto for playback and publishing.](architecture.svg)

## Guides & related repositories

- [Installation and network access](INSTALL.md) · [Players and Studio](docs/public/players-and-studio.md) · [Backups and recovery](docs/public/operations.md)
- [Privacy](PRIVACY.md) · [Security reports](SECURITY.md) · [Changes](CHANGELOG.md)
- [Architecture](ARCHITECTURE.md) · [Development](docs/public/development.md) · [Contributing](CONTRIBUTING.md) · [Releasing](RELEASING.md)
- Container image: [GitHub Container Registry](https://github.com/clevermischief/kit-and-bard/pkgs/container/kit-and-bard) · [Docker Hub](https://hub.docker.com/r/clevermischief/kit-and-bard). [Verify a release](INSTALL.md#verify-a-release) before you start it.
- [Weekly check-in receiver](https://github.com/clevermischief/kit-and-bard-checkin) — public, open-source (`MIT`) Cloudflare Worker for the optional, off-by-default anonymous weekly check-in described in [PRIVACY.md](PRIVACY.md).

## License

The application uses [AGPL-3.0-only](LICENSE). Standalone guides use [CC BY 4.0](legal/licenses/CC-BY-4.0.txt). See the [license guide](docs/licensing.md), [NOTICE](NOTICE), and [third-party notices](THIRD_PARTY_NOTICES.md) for component licenses and credits.

Kit & Bard is independent of Yoto Ltd. See [trademarks](TRADEMARKS.md).
