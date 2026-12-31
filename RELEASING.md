# Releasing Kit & Bard

Use the [Release workflow](.github/workflows/release.yml) only in the public source repository. It archives the entire selected commit. Check the file list and history before enabling releases.

## Prepare a candidate

1. Choose the exact public commit. Check [CI](.github/workflows/ci.yml), [build and test results](docs/public/development.md), [changelog](CHANGELOG.md), [notices](THIRD_PARTY_NOTICES.md), [privacy](PRIVACY.md), and [security reporting](SECURITY.md). Confirm the application version, workspace versions, and Herald API version separately.
2. Confirm that the release environment requires review and that GitHub Packages, release write access, attestations, and OIDC signing are configured. Verify that private vulnerability reporting is enabled.
3. Dispatch **Release** manually for the candidate, for example `0.1.0-rc.1`, with **publish** off. Use the version without a leading `v`. The workflow builds a source archive and smoke-tests Linux AMD64 and ARM64 images, the version output, 7-Zip, FFmpeg, and startup in all three workspace configurations. ARM64 may run under emulation.
4. Inspect the archive and checksum. Rehearse a fresh [installation](INSTALL.md) and [backup and recovery](docs/public/operations.md) using disposable data. Verify the source matches the binary and the source link works.

## Publish and sign

Publishing requires explicit approval. A pushed version tag such as `v0.1.0` requests publication automatically. For a manual run, select the reviewed ref and enable **publish** only after approval. Verify the release tag points to the exact tested commit before approving the environment.

The workflow pushes the multi-platform image to `ghcr.io/clevermischief/kit-and-bard` and signs its manifest digest with keyless Cosign. It generates an SPDX software bill of materials, writes the image reference to `IMAGE_DIGEST.txt`, computes `SHA256SUMS.txt`, and attests the release files. A version containing a hyphen is marked as a prerelease.

## Verify the published artifacts

Download all release files into a clean directory. With GitHub CLI and Cosign installed, use the actual workflow ref for the certificate identity. For a tag-triggered release, run the following in Bash with the correct tag.

```bash
set -eu
tag=v0.1.0
repo=clevermischief/kit-and-bard
sha256sum -c SHA256SUMS.txt
for file in *.tar.gz *.spdx.json IMAGE_DIGEST.txt SHA256SUMS.txt; do
  gh attestation verify "$file" --repo "$repo"
done
cosign verify "$(cat IMAGE_DIGEST.txt)" \
  --certificate-identity "https://github.com/$repo/.github/workflows/release.yml@refs/tags/$tag" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Compare the attested source commit to the reviewed tag. Check both image platforms and the release links. Stop distribution if a digest, signature, attestation, or source comparison fails. Retain the last verified image digest and pre-upgrade backup for rollback.
