# Third-party notices and release inventory

This inventory tracks the separate licenses and third-party components included in Kit & Bard
source and container builds (`linux/amd64` and `linux/arm64`). The application license (`AGPL-3.0-only`)
does not replace any third-party license terms; preserve all required notices when redistributing.

## Source and generated assets

- **Card-scan WASM crate** (`crates/card-scan-wasm/`, zero external Rust crate dependencies) and
  compiled `web/src/lib/card-scan/wasm-bytes.gen.ts`: [Apache License 2.0](legal/licenses/Apache-2.0.txt).
  The compiler links parts of the Rust standard library into the compiled module. The standard
  library is under MIT or Apache-2.0 terms at the recipient's choice, with the exceptions the
  pinned toolchain's own document names. `web/public/legal/third-party-web.txt` holds those
  terms and the license files of the crates the standard library is built with.
  The TEBLID-256 pattern table (`crates/card-scan-wasm/src/patterns.rs`) adapts OpenCV contrib's
  `teblid.p256.hpp` parameter file to Rust tuples with precomputed integer thresholds, based on
  Iago Suárez, José M. Buenaposada, and Luis Baumela, *Revisiting Binary Local Image Description
  for Resource Limited Devices* (<https://arxiv.org/abs/2108.08380>).
- **Pixel Lab evaluation corpus** (`web/testdata/pixel-cc/`): seven photographs from Wikimedia
  Commons and five OpenMoji illustrations. `web/testdata/pixel-cc/manifest.json` records creators,
  sources, licenses and transformations: two photographs under `CC BY 2.0`, three under
  `CC BY-SA 3.0`, two under `CC BY-SA 4.0`, and the five illustrations under `CC BY-SA 4.0`.
  Preserve these credits with exported test fixtures.
- **Common-password list** (`internal/backup/common-passwords.txt`, compiled into the server):
  passwords of 15 to 128 characters from two files of
  [SecLists](https://github.com/danielmiessler/SecLists), under the
  [MIT License](legal/licenses/SecLists-MIT.txt). SecLists took the first file from
  [Pwdb-Public](https://github.com/ignis-sec/Pwdb-Public), under its own
  [MIT License](legal/licenses/Pwdb-Public-MIT.txt). It credits the second to the UK National
  Cyber Security Centre.

## License texts

Four tracked files hold the full license texts, and every build of the app serves them. Settings
links to all four.

- [`web/public/legal/license.txt`](web/public/legal/license.txt) and
  [`web/public/legal/notice.txt`](web/public/legal/notice.txt), served at `/legal/license.txt`
  and `/legal/notice.txt`: copies of [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE), the terms of
  Kit & Bard itself. The release image also holds both under `/usr/local/share/kitandbard/`.

- [`web/public/legal/third-party-server.txt`](web/public/legal/third-party-server.txt), served at
  `/legal/third-party-server.txt`: the Go release, every module in `go.mod` and the
  common-password list.
- [`web/public/legal/third-party-web.txt`](web/public/legal/third-party-web.txt), served at
  `/legal/third-party-web.txt`: every npm package the web build takes code, styles or fonts
  from, the card-scan pattern table and the Rust standard library.

After a change to `go.mod`, `web/package-lock.json`, `LICENSE`, `NOTICE` or the Rust toolchain
in `crates/card-scan-wasm/rust-toolchain.toml`, run
`python deploy/dependency_notices.py write`. It copies each text from the Go module cache, the
Go release, `web/node_modules` and the pinned Rust toolchain, and downloads nothing. `python deploy/dependency_notices.py check`
and `deploy/test_dependency_notices.py` fail when a pinned version has no text in these files
or no row below. The web build stops when it loads a package that has no text.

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
| `@inlang/paraglide-js` | `2.29.1` | MIT (generated message runtime) |
| `tailwindcss` | `4.3.3` | MIT |
| `swagger-ui-dist` | `5.35.1` | Apache-2.0 (bundled for `/docs/api.html`) |
| `@floating-ui/core` | `1.8.0` | MIT (loaded through `bits-ui`) |
| `@floating-ui/dom` | `1.8.0` | MIT (loaded through `bits-ui`) |
| `@floating-ui/utils` | `0.2.12` | MIT (loaded through `bits-ui`) |
| `clsx` | `2.1.1` | MIT (loaded through `svelte`) |
| `esm-env` | `1.2.2` | MIT (loaded through `svelte`) |
| `inline-style-parser` | `0.2.7` | MIT (loaded through `bits-ui`) |
| `runed` | `0.35.1` | MIT (loaded through `bits-ui`) |
| `style-to-object` | `1.0.14` | MIT (loaded through `bits-ui`) |
| `svelte-toolbelt` | `0.10.6` | MIT text in its `LICENSE` file; its package metadata names no license (loaded through `bits-ui`) |
| `tabbable` | `6.5.0` | MIT (loaded through `bits-ui`) |
| `vite` | `8.4.4` | MIT (the build tool; its preload helper is part of the bundle) |

## Container helper programs

Kit & Bard runs both helper programs as separate processes and never links them.

### Release image (`deploy/Dockerfile.release`, `linux/amd64` and `linux/arm64`)

The image build makes both programs from the inputs listed with their SHA-256 in
`deploy/helpers/inputs.sha256`. [The recipe](deploy/helpers/README.md) describes each step.

| Component | In the image | Notices in the image |
| :-- | :-- | :-- |
| FFmpeg 8.1.4 | `/usr/local/bin/ffmpeg`, compiled from the unmodified release by `deploy/helpers/build.sh`, with only the audio formats and filters Studio uses. Its build configuration reports the licence as "LGPL version 2.1 or later". | `/usr/local/share/ffmpeg/`: `LICENSE.txt`, `LICENSE.md`, `CREDITS` and the build configuration |
| LAME 3.100 | `libmp3lame.so.0`, compiled from the unmodified release and loaded by FFmpeg as a shared library | `/usr/local/share/helpers/`: `LAME-COPYING`, `LAME-LICENSE`, `LAME-copyright` |
| 7-Zip 26.05 | `/usr/local/bin/7zz`, the unchanged program from the official Linux archive | `/usr/local/share/7zip/`: `License.txt`, `copying.txt`, `unRarLicense.txt` |
| Debian glibc `2.36-9+deb12u14` | The loader and the shared C libraries both programs load, copied from the pinned Debian builder image | `/usr/local/share/helpers/`: `glibc-copyright` and the GNU licence texts |
| Debian gcc-12 `12.2.0-14+deb12u1` | `libgcc_s.so.1` and `libstdc++.so.6`, copied from the same builder image | `/usr/local/share/helpers/`: `GCC-copyright` and the GNU licence texts |
| Debian ca-certificates `20250419~deb12u2` | `/etc/ssl/certs/ca-certificates.crt`, the certificate authority list copied unchanged from the same builder image. The list is Mozilla's, under the Mozilla Public License 2.0. | `/usr/local/share/helpers/ca-certificates-copyright`, which holds that licence |

`/usr/local/share/helpers/NOTICE.md` in the image lists these components. `sources.sha256`
beside it holds the SHA-256 of `helper-sources.zip`. That archive holds the source of all
six components, the Debian patches and the build scripts. Each
[release](https://github.com/clevermischief/kit-and-bard/releases) includes it as a signed
download, beside the source of Kit & Bard itself. The release record names its SHA-256, and
the release tools stop when the digest in an image differs from that archive.

### Development image recipe (`deploy/Dockerfile`)

`deploy/Dockerfile` takes downloaded programs. The release workflow does not use it.

- **7-Zip (`7zzs`)** `26.05` (`deploy/fetch_7zip.py`, `amd64` + `arm64`): the static program
  from the official Linux archive, with the upstream `License.txt`.
- **FFmpeg (LGPL build with `libmp3lame`)** `n8.1.3-1018-g945159fc5b` (`deploy/fetch_ffmpeg.py`,
  `amd64` + `arm64`, built without `--enable-gpl`): a build from the FFmpeg-Builds project,
  with its `LICENSE.txt`. The recipe also takes the loader and the glibc libraries this
  program loads from its build image.
