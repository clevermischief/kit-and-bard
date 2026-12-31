# Install Kit & Bard

The container targets Linux on AMD64 and ARM64. You need Docker with Compose, persistent storage, and a browser. Use a new folder for a new installation. For an existing installation, follow [upgrades and recovery](docs/public/operations.md).

## Start the server

For the release candidate, follow the [local build steps](README.md#run-it-locally). If you already have a verified release image, copy [compose.yaml](deploy/public/compose.yaml) and [.env.example](deploy/public/.env.example) into an empty folder. Rename the example to `.env` and set `KB_IMAGE` to the complete reference from the release’s `IMAGE_DIGEST.txt`.

Keep the folder name stable. Compose uses it to locate the `household` volume, which holds your data and master key. Set these values in `.env` before starting or changing the service.

| Setting | Recommended starting value |
| --- | --- |
| `KB_TIMEZONE` | Your IANA time zone, such as `America/New_York`, for routines and daily totals |
| `KB_MODULES` | `players,studio` for both workspaces, or just `players` or `studio` |
| `KB_AUTH_MODE` | `admin` for one local administrator |
| `KB_PUBLIC_URL` | `http://localhost:8080` for this computer. If you change `KB_PORT`, change the URL too. |

From the installation folder, apply the settings and check startup.

```sh
docker compose config --quiet
docker compose up -d
docker compose ps
docker compose logs kitandbard
```

Open [localhost:8080](http://localhost:8080). Create an administrator with the one-time setup code and a password of at least 12 characters. If you restart before setup, use the latest code. Keep logs and `.env` private.

## Connect a Yoto account

1. By default, Kit & Bard uses its built-in public Yoto applications for Players and Studio via the static browser-only callback relay at `https://auth.kitandbard.com/callback`. Open **Settings › Account** (or follow the setup guide) and click **Connect account** for each enabled workspace. Players requests device and library access; Studio requests card and media permissions without device control.
2. The first time you sign in from a browser, `auth.kitandbard.com` asks for your Kit & Bard server address (such as `http://localhost:8080`, `http://192.168.1.50:8080`, or `https://kitandbard.home.example`) and saves it only in that browser to hand the sign-in back to your server.
3. **Optional — use your own Yoto developer app:** You can register your own public PKCE client in the [Yoto developer portal](https://dashboard.yoto.dev/) with the callback address shown under **Settings › Account › Yoto developer app settings** (for local setup, `http://localhost:8080/yoto/callback`). Set initial overrides with `KB_PLAYERS_CLIENT_ID` / `KB_STUDIO_CLIENT_ID` in `.env`, or change and switch back to the built-in defaults anytime in **Settings › Account**.
4. In Players, choose a player and a card. In Studio, review a draft before uploading audio or publishing. See [the workspace guide](docs/public/players-and-studio.md).

## Connect from a phone or tablet

Use an HTTPS reverse proxy. Keep the port bound to loopback and forward to `http://127.0.0.1:8080`. Preserve the original Host and browser headers and disable buffering for server-sent events. Keep paths, queries, authorization headers, cookies, and redirects out of proxy logs. Jukebox links contain keys.

Set `KB_PUBLIC_URL` to the exact HTTPS origin, register the new callback ending in `/yoto/callback`, and run `docker compose up -d`. HTTPS enables browser features such as camera and microphone access, installation, and push notifications where supported.

Plain HTTP is an option only on a trusted private network. Bind the Compose port to the private interface and set the matching HTTP origin in `KB_PUBLIC_URL`. Outside loopback, the Yoto callback still requires HTTPS. Register the HTTPS address shown in Settings and use the paste-back flow. Browser features that require a secure context will be unavailable.

Anyone who can reach a service running with `KB_AUTH_MODE=none` can administer it. Never expose that mode to the internet. See [security](SECURITY.md) and [storage and backups](docs/public/operations.md).
