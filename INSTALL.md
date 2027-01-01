# Install Kit & Bard

The container targets Linux on AMD64. An ARM64 image is included as an alpha: it is built and smoke-tested under emulation only, and this release image has not been run on ARM64 hardware. You need Docker with Compose, persistent storage, and a browser. Use a new folder for a new installation. For an existing installation, follow [upgrades and recovery](docs/public/operations.md).

## Verify a release

Check a release before the first start and before each upgrade. You need Python 3.11 or newer, OpenSSH and [Cosign 3.1.7](https://github.com/sigstore/cosign/releases/tag/v3.1.7). Stop if any step fails. On Windows, run the commands in Git Bash and use `python` in place of `python3`.

1. Get the release signers file from the [release signing key page](https://kitandbard.com/release-key/) and save it as `kitandbard_allowed_signers`. It holds one line: `kitandbard-release`, a space and the public key. Print its fingerprint with `ssh-keygen -l -f kitandbard_allowed_signers` and compare it with the fingerprint in the release notes on GitHub. Do this once, and again if the key ever changes.
2. Download all files of one release into a new folder, next to the signers file. Check the source archive and unpack it.

   ```sh
   file=kit-and-bard-0.1.0-src.tar.gz
   ssh-keygen -Y verify -f kitandbard_allowed_signers -I kitandbard-release \
     -n release@kitandbard.com -s "$file.sha256.sig" < "$file.sha256" &&
     sha256sum "$file" | tr '*' ' ' | cmp - "$file.sha256" &&
     tar -xzf "$file"
   ```

   Use the same command with `file=helper-sources.zip` for the sources of the FFmpeg and 7-Zip programs in the image. Leave out the last line and the `&&` before it. The `tr` step replaces the `*` that `sha256sum` writes before the file name on Windows.
3. Check the image with the verifier from the archive. Use `hub` in place of `ghcr` for Docker Hub. Both hold the same image. If `cosign` is not on your `PATH`, add `--cosign` and the path of the Cosign program.

   ```sh
   python3 -I -B kit-and-bard-0.1.0/deploy/release/verify_image.py ghcr . \
     --signers kitandbard_allowed_signers --helper-sources helper-sources.zip
   ```

The verifier reads `cosign.pub`, `cosign.pub.sig`, `release.json`, `release.json.sig` and `image.sigstore.json`. It checks that the release key endorsed the image signing key and the release record, that the registry returns exactly the image the record names for both platforms, and that the image signature covers that image and that record. It then prints the version, the source commit and one line such as `Image ghcr.io/clevermischief/kit-and-bard@sha256:…`. Use that reference as `KB_IMAGE`. On an error it prints `Verification failed. Do not start the image.`

The image signature is a file in the release. It has no entry in a public transparency log and no trusted timestamp, so it does not show when the image was signed. It shows that the holder of the release key endorsed this image for this version and commit.

## Start the server

Copy [compose.yaml](deploy/public/compose.yaml) and [.env.example](deploy/public/.env.example) into an empty folder. Rename the example to `.env` and set `KB_IMAGE` to the pinned reference that the [release check](#verify-a-release) prints for GHCR or Docker Hub. To build the image from the source instead, follow the [local build steps](README.md#run-it-locally).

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
