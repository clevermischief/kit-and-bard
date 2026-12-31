# Development & building from source

## Prerequisites

- **Go** `1.26.12` or newer (pure Go SQLite via `modernc.org/sqlite`, no cgo required for static builds).
- **Docker** (recommended for the digest-pinned Node 24 frontend build container and Linux race tests) or **Node.js 24 LTS** with `npm`.
- **Rust** toolchain matching `crates/card-scan-wasm/rust-toolchain.toml` (only needed when rebuilding the card-scan WASM module).

## Build and run locally

1. Build the embedded web application (`web/dist/app`):
   ```bash
   sh scripts/npm.sh ci
   sh scripts/npm.sh run build
   ```
   *(Or directly inside `web/`: `npm ci && npm run build`.)*
2. Run the Go server:
   ```bash
   go run -tags nodynamic ./cmd/kitandbard
   ```
3. Build a static Linux binary (`CGO_ENABLED=0` requires `-tags nodynamic`):
   ```bash
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nodynamic -trimpath \
     -ldflags "-s -w -X main.releaseVersion=0.1.0-rc.1 -X main.sourceURL=https://github.com/clevermischief/kit-and-bard" \
     -o kitandbard ./cmd/kitandbard
   ```

## Running offline tests and checks

All automated tests run completely offline using local fakes, replay fixtures, and temporary databases:

- **Go unit & integration tests:** `go test -tags nodynamic ./...`
- **Go race detector (Linux container):** `sh scripts/test-race.sh`
- **Go lint:** `golangci-lint run --build-tags nodynamic ./...`
- **Web checks (localization, Paraglide, formatting, `svelte-check`, ESLint, Vitest):** `sh scripts/npm.sh run check`
- **Rust WASM crate:** `cd crates/card-scan-wasm && cargo fmt --check && cargo clippy --all-targets -- -D warnings && cargo test`
- **Rebuild WASM bytes:** `sh scripts/build-scan-wasm.sh`
- **Regenerate TypeScript API types:** `go generate ./internal/server`

## Building multi-arch container images

`deploy/Dockerfile.release` builds self-contained `scratch` images for `linux/amd64` and `linux/arm64` containing the static `kitandbard` binary, CA certificates, and the `7zz` and `ffmpeg` helpers with their runtime libraries, licenses and notices. The build downloads the helper inputs, checks each SHA-256, and compiles FFmpeg and LAME with the network disabled. The compile adds build time, most of all for an emulated platform. See the [helper recipe](../../deploy/helpers/README.md).

```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  -f deploy/Dockerfile.release \
  --build-arg KB_VERSION=0.1.0-rc.1 \
  --build-arg KB_SOURCE_URL=https://github.com/clevermischief/kit-and-bard \
  --output type=oci,dest=kitandbard.tar .
```

## Contributing

See [CONTRIBUTING.md](../../CONTRIBUTING.md), [LICENSE](../../LICENSE), and [PRIVACY.md](../../PRIVACY.md).
