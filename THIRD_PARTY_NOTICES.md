# Third-party notices and release inventory

This inventory tracks the separate licenses and third-party components included in Kit & Bard
source and container builds (`linux/amd64` and `linux/arm64`). The application license (`AGPL-3.0-only`)
does not replace any third-party license terms; preserve all required notices when redistributing.

## Source and generated assets

- **Card-scan WASM crate** (`crates/card-scan-wasm/`, zero external Rust crate dependencies) and
  compiled `web/src/lib/card-scan/wasm-bytes.gen.ts`: [Apache License 2.0](legal/licenses/Apache-2.0.txt).
  The TEBLID-256 pattern table (`crates/card-scan-wasm/src/patterns.rs`) adapts OpenCV contrib's
  `teblid.p256.hpp` parameter file to Rust tuples with precomputed integer thresholds, based on
  Iago Suárez, José M. Buenaposada, and Luis Baumela, *Revisiting Binary Local Image Description
  for Resource Limited Devices* (<https://arxiv.org/abs/2108.08380>).
- **Pixel Lab evaluation corpus** (`web/testdata/pixel-cc/`): seven photographs from Wikimedia
  Commons and five OpenMoji illustrations. `web/testdata/pixel-cc/manifest.json` records creators,
  sources, licenses (`CC BY 4.0` / `CC BY-SA`), and transformations. Preserve these credits with
  exported test fixtures.

## Go application dependencies (`go.mod`, Go `1.26.12`)

| Module | Version | License / Notice |
| :-- | :-- | :-- |
| `github.com/eclipse/paho.mqtt.golang` | `v1.5.1` | Dual EPL-2.0 / BSD-3-Clause; redistributed under BSD-3-Clause. Retain copyright, conditions, and disclaimer. |
| `github.com/gen2brain/webp` | `v0.6.4` | MIT (pure-Go WebP encoder/decoder via embedded libwebp/WASM or pure Go with `-tags nodynamic`). |
| `github.com/gorilla/websocket` | `v1.5.4-0.20240701034025-d67f41855da4` | BSD-2-Clause. |
| `golang.org/x/crypto` | `v0.60.0` | BSD-3-Clause (Go Authors). |
| `golang.org/x/net` | `v0.64.0` | BSD-3-Clause (Go Authors). |
| `golang.org/x/sync` | `v0.25.0` | BSD-3-Clause (Go Authors). |
| `golang.org/x/sys` | `v0.50.0` | BSD-3-Clause (Go Authors). |
| `golang.org/x/text` | `v0.44.0` | BSD-3-Clause (Go Authors). |
| `modernc.org/sqlite` | `v1.61.0` | BSD-3-Clause (Go wrapper) + Public Domain (SQLite). |
| `modernc.org/libc` | `v1.79.0` | BSD-3-Clause (plus bundled C runtime notices in `LICENSE-3RD-PARTY`). |
| `modernc.org/mathutil` | `v1.7.1` | BSD-3-Clause. |
| `modernc.org/memory` | `v1.12.1` | BSD-3-Clause. |
| `github.com/dustin/go-humanize` | `v1.1.0` | MIT. |
| `github.com/ebitengine/purego` | `v0.10.1` | Apache-2.0. |
| `github.com/google/uuid` | `v1.6.0` | BSD-3-Clause. |
| `github.com/mattn/go-isatty` | `v0.0.24` | MIT. |
| `github.com/ncruces/go-strftime` | `v1.1.0` | MIT. |
| `github.com/remyoudompheng/bigfft` | `v0.0.0-20230129092748-24d4a6f8daec` | BSD-3-Clause. |

## Web bundle dependencies (`web/package.json` / `web/package-lock.json`)

| Package | Version | License |
| :-- | :-- | :-- |
| `@fontsource-variable/fredoka` | `5.3.1` | OFL-1.1 (fonts) / MIT (package) |
| `@fontsource-variable/inter` | `5.3.0` | OFL-1.1 (fonts) / MIT (package) |
| `@fontsource-variable/lora` | `5.3.1` | OFL-1.1 (fonts) / MIT (package) |
| `@fontsource-variable/plus-jakarta-sans` | `5.3.0` | OFL-1.1 (fonts) / MIT (package) |
| `@fontsource/bangers` | `5.3.1` | OFL-1.1 (fonts) / MIT (package) |
| `@fontsource/patrick-hand` | `5.3.1` | OFL-1.1 (fonts) / MIT (package) |
| `@internationalized/date` | `3.12.4` | Apache-2.0 |
| `bits-ui` | `2.20.0` | MIT (includes transitive `svelte-toolbelt` / `@floating-ui/dom`, MIT) |
| `svelte` | `5.57.2` | MIT |
| `@inlang/paraglide-js` | `2.29.1` | Apache-2.0 / MIT (generated message runtime) |
| `tailwindcss` | `4.3.3` | MIT |
| `swagger-ui-dist` | `5.35.1` | Apache-2.0 (bundled for `/docs/api.html`) |

## Container runtime helpers (`deploy/Dockerfile.release` & `deploy/Dockerfile`)

Kit & Bard executes both helper binaries as separate subprocesses and never links them:

- **7-Zip (`7zzs`)** `26.05` (`deploy/fetch_7zip.py`, `amd64` + `arm64`): GNU LGPL-2.1-or-later
  (with unRAR/BSD-3-Clause components as listed in upstream `License.txt`). Shipped inside the
  container at `/usr/local/share/7zip/License.txt`.
- **FFmpeg (LGPL build with `libmp3lame`)** `n8.1.3-1018-g945159fc5b` (`deploy/fetch_ffmpeg.py`,
  `amd64` + `arm64`, built without `--enable-gpl`): GNU LGPL-2.1-or-later. Shipped inside the
  container at `/usr/local/share/ffmpeg/LICENSE.txt`, alongside target-architecture Debian bookworm
  `glibc` shared libraries (`LGPL-2.1-or-later`) and CA certificates (`ca-certificates.crt`).
