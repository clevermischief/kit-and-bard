# Releasing Kit & Bard

A maintainer builds, signs and publishes a release by hand, from their own computer. No release credential and no signing key is stored on GitHub. The [Release workflow](.github/workflows/release.yml) is a build-and-test check only. It cannot push an image, sign anything or create a release.

The `main` branch holds the latest release and the fixes to it. Work on the next release arrives there when that release is made.

## What a release contains

| File | Signed with |
| --- | --- |
| `kit-and-bard-<version>-src.tar.gz` and `helper-sources.zip` | Covered by their checksum files |
| The two `.sha256` files | The release key, purpose `release@kitandbard.com`. This adds a `.sha256.sig` file beside each. |
| `cosign.pub` and `release.json` | The release key, purpose `cosign@kitandbard.com`. This adds `cosign.pub.sig` and `release.json.sig`. |
| `image.sigstore.json` | The Cosign key. It signs the digest of the image index. |
| The image index for `linux/amd64` and `linux/arm64` | Named by digest in `release.json` and in the Cosign signature |

There are two keys. The **release key** is an OpenSSH key with the signer name `kitandbard-release`. It signs the two checksum files, and it endorses the Cosign public key and the release record. The **Cosign key** signs the image and nothing else. A recipient needs to trust only the release key.

`release.json` binds the version, the full public commit, both image locations, the digest of the image index, the digest of each platform image and the SHA-256 of `helper-sources.zip`. The same index digest goes to `ghcr.io/clevermischief/kit-and-bard` and to `docker.io/clevermischief/kit-and-bard`.

The image signature is a file. Signing uploads nothing, writes to no transparency log and gets no trusted timestamp. So there is no public record of when a signature was made, and nobody else can see that a signature exists until the file is published. Trust rests on the release key alone. Keep the reviewed record of each release.

## Decisions that stay separate

Each of these needs its own explicit approval. One does not imply the next.

- updating the public source;
- choosing the version and creating its tag;
- signing with the real keys;
- each push to a registry and each tag there;
- creating and publishing the GitHub release;
- changing the visibility of a repository or a package.

## Tools and trusted inputs

- Git, Python 3.11 or newer, and Docker with Buildx. The build needs a builder that writes an OCI layout for two platforms, such as a `docker-container` builder with emulation for the other platform.
- OpenSSH with `ssh-keygen -Y sign` and `-Y verify`.
- [Cosign 3.1.7](https://github.com/sigstore/cosign/releases/tag/v3.1.7), the official program for Windows AMD64 or Linux AMD64. The signing tool refuses any other file. The two SHA-256 values are in [image_cosign.py](deploy/release/image_cosign.py). Compare them with the upstream checksum file before the first use.
- A way to copy the OCI layout to a registry that keeps every digest. The steps below use Docker itself, which needs its [containerd image store](https://docs.docker.com/engine/storage/containerd/). [Skopeo](https://github.com/containers/skopeo) does the same with `copy --all --preserve-digests`. Record the tool and its version with the release.
- The release signers file, `kitandbard_allowed_signers`, and the release key fingerprint, each from your own record.

All tools in `deploy/release` use the Python standard library only. Run their offline tests with `python3 -B -m unittest discover -s deploy/release -p "test_*.py"`.

The commands below are for a POSIX shell and use these names. In PowerShell, set the same values as variables and use `python` in place of `python3`.

```sh
cosign=/path/to/cosign                       # the checked Cosign 3.1.7 program
signers=/path/to/kitandbard_allowed_signers  # public
release_key=/path/to/kitandbard_release      # private, stays where it is
cosign_public=/path/to/cosign.pub            # public
cosign_key=/path/to/cosign.key               # private, stays where it is
```

If an SSH agent holds the release key, set `release_key` to the public key file and add `-U` to each `ssh-keygen -Y sign` command. OpenSSH then signs through the agent only.

## 1. Check the candidate

1. Choose the exact public commit. Check [CI](.github/workflows/ci.yml), the [build and test results](docs/public/development.md), the [changelog](CHANGELOG.md), the [notices](THIRD_PARTY_NOTICES.md), [privacy](PRIVACY.md) and [security reporting](SECURITY.md). The first version heading in the changelog must be `## [<version>]`. Confirm the application version, the workspace versions and the Herald API version separately.
2. Dispatch **Release** by hand for that commit with the version, without a leading `v`. It runs the offline checks of the [helper recipe](deploy/helpers/README.md) and of the release tools, builds the source archive, and builds and smoke-tests both platforms: the version output, 7-Zip, FFmpeg and startup in all three workspace configurations. It then runs the [upgrade check](deploy/release/upgrade_check.py): the published `latest` image starts on a new data folder and stops, and the candidate must start on that folder and report healthy. This shows that an upgrade starts. It does not compare the content. ARM64 runs under emulation and takes much longer.
3. Each image build downloads the inputs of FFmpeg and 7-Zip listed in `deploy/helpers/inputs.sha256`, checks every SHA-256, and compiles with the network disabled. The run stops unless the SHA-256 of `helper-sources.zip` equals `/usr/local/share/helpers/sources.sha256` in the image.
4. Rehearse a fresh [installation](INSTALL.md) and a [backup and recovery](docs/public/operations.md) with disposable data.

The workflow result is evidence about the commit. The release image is the one you build in step 3 below, not the one the workflow built.

## 2. Rehearse with test keys

```sh
python3 -B deploy/release/rehearsal.py --cosign "$cosign"
```

The rehearsal makes throwaway OpenSSH and Cosign keys in a temporary folder, signs and verifies two downloads and a small two-platform image, and then presents wrong inputs: changed bytes, another signer, a swapped file or digest, and a test signature offered as a release. It stops with an error if any of them is accepted. It deletes its keys and files at the end. It never opens a real key and never uses the network. Add `--layout <folder>` to run the image half on a real layout as well.

## 3. Build once

Work in a clean checkout of the public commit. Use a new folder outside the checkout for everything the release produces.

```sh
version=0.1.0
commit=$(git rev-parse HEAD)
work=../kit-and-bard-$version
docker buildx build --file deploy/Dockerfile.release \
  --platform linux/amd64,linux/arm64 --provenance=false --sbom=false \
  --build-arg "KB_VERSION=$version" \
  --build-arg KB_SOURCE_URL=https://github.com/clevermischief/kit-and-bard \
  --output "type=oci,dest=$work/layout,tar=false" .
docker buildx build --file deploy/Dockerfile.release --platform linux/amd64 \
  --target helper-package --output "type=local,dest=$work/helper-package" .
```

The layout must hold one index with exactly the two platform images. Attestation entries would change what is signed, so the build turns them off and the tools refuse a layout that has them. A rebuild gives new digests. After a rebuild, start again from here with new folders.

## 4. Sign the downloads

```sh
python3 -B deploy/release/downloads.py prepare "$version" "$commit" "$work/helper-package" "$work/release"
```

This writes the source archive, `helper-sources.zip` and one `.sha256` file for each. The source archive is `git archive` of the commit, the same recipe the workflow uses. Compare the two SHA-256 values with your own record of the reviewed files. Then sign the two checksum files and verify all six files.

```sh
ssh-keygen -Y sign -f "$release_key" -n release@kitandbard.com \
  "$work/release/kit-and-bard-$version-src.tar.gz.sha256" "$work/release/helper-sources.zip.sha256"
python3 -B deploy/release/downloads.py verify "$version" "$commit" "$work/release" --signers "$signers"
```

## 5. Sign the image

```sh
python3 -B deploy/release/image_signing.py prepare "$work/layout" "$work/image" \
  --public "$cosign_public" --version "$version" --revision "$commit" \
  --helper-sources "$work/release/helper-sources.zip"
```

`prepare` reads every blob of the layout, checks the version label and the helper source digest inside both platform images, and writes `cosign.pub` and `release.json`. Read `release.json`. Compare the version, the commit, both locations, the three digests and the Cosign key hash with your own record. Then endorse both files with the release key, sign the index with the Cosign key, and verify.

```sh
ssh-keygen -Y sign -f "$release_key" -n cosign@kitandbard.com "$work/image/cosign.pub" "$work/image/release.json"
python3 -B deploy/release/image_signing.py sign "$work/layout" "$work/image" \
  --cosign "$cosign" --signers "$signers" --key "$cosign_key"
python3 -B deploy/release/image_signing.py verify "$work/layout" "$work/image" \
  --cosign "$cosign" --signers "$signers"
```

`sign` checks both endorsements and compares the record with the layout before Cosign asks for its password. Cosign asks twice at its own hidden prompt. `sign` writes `image.sigstore.json` only after the new signature verified, and it never replaces one. A real signature also requires that the SHA-256 of the signers file equals `RELEASE_SIGNERS_SHA256` in [image_signing.py](deploy/release/image_signing.py). Never pass a password as an argument or in the environment.

Copy the five files from `$work/image` into `$work/release`. That folder now holds the eleven release files.

## 6. Publish

Every step in this section writes outside your computer. Do one at a time, check it, and record it before the next.

1. Sign in to one registry. Load the layout into Docker once. Then name the image by the digest of its index, with the exact version tag, and push it.

   ```sh
   index=sha256:REPLACE_WITH_INDEX_FROM_RELEASE_JSON
   tar -cf "$work/layout.tar" -C "$work/layout" .
   docker load --input "$work/layout.tar"
   docker tag "$index" "ghcr.io/clevermischief/kit-and-bard:$version"
   docker push "ghcr.io/clevermischief/kit-and-bard:$version"
   ```

   `docker load` reports a name that cannot be used, so refer to the image by `$index`. The digest that `docker push` prints must equal `index` in `release.json`. If it differs, stop: the copy changed the image.

2. Read it back as a recipient with the [verifier](deploy/release/verify_image.py). It fetches the index by the digest in `release.json`, compares the bytes and checks the signature. While the repository is private, sign in with Docker and add `--docker`.

   ```sh
   python3 -I -B deploy/release/verify_image.py ghcr "$work/release" --signers "$signers" \
     --cosign "$cosign" --helper-sources "$work/release/helper-sources.zip"
   ```

   Pull the printed reference on each platform you can test, check `--version`, and rehearse the [installation](INSTALL.md) with it.
3. Repeat the tag, the push and step 2 for `docker.io/clevermischief/kit-and-bard` and `hub`. The image is already loaded.
4. For a stable version, add the minor tag and `latest` at each registry with the same two commands, for example `:0.1` and `:latest`. A version with a hyphen gets its exact tag only. Read each tag back. Its `Digest` line must equal `index` in `release.json`.

   ```sh
   docker buildx imagetools inspect "ghcr.io/clevermischief/kit-and-bard:latest"
   ```

5. Create the tag `v<version>` on the reviewed commit and push it. Check that it points to that commit.
6. Create the GitHub release as a draft with the eleven files, for example with `gh release create "v$version" --draft --verify-tag "$work/release"/*`. Put the [verification steps](INSTALL.md#verify-a-release) and the release key fingerprint in its notes. Download the files into a new folder, run `downloads.py verify` and the image verifier on that folder, then publish the draft. Mark a version with a hyphen as a prerelease.
7. Start **Install guide** by hand. It runs the [release check of the install guide](INSTALL.md#verify-a-release) as written, on Linux and on Windows, against the published files and both registries. It also runs once a week. A failure means a reader who follows the guide is stopped, so fix the guide or the release before you announce it.

Never move or delete an exact version tag. Fix a faulty release with a new version, then move the minor tag and `latest` to it. Announce only the locations that passed the recipient check.

## Recover from an interrupted step

Look at what exists before you repeat anything. Retry only the missing step.

| Stopped during | What to do |
| --- | --- |
| The build | Delete the incomplete layout folder and build again. Nothing was signed. |
| `downloads.py prepare` | Delete the incomplete release folder and run it again. It never writes into an existing folder. |
| Signing the checksum files | Keep the `.sha256.sig` files that exist. Sign only the checksum file that has none, then run `verify`. Do not overwrite a signature. |
| `image_signing.py prepare` | Delete the incomplete image folder and run it again. |
| Endorsing `cosign.pub` and `release.json` | Sign only the file that has no `.sig`, then continue with `sign`. |
| `image_signing.py sign` | If `image.sigstore.json` exists, run `verify` only. If it does not, run `sign` again. For any other state, stop, keep the folder and investigate before starting over in a new folder. |
| A copy to a registry | Run the same copy again. It sends the same bytes under the same digests. Then run the recipient check. |
| Tags at a registry | Read each tag back. Add only the tags that are missing or point elsewhere. |
| The GitHub release | Keep it as a draft. Compare its files with `$work/release` and upload only what is missing. |

If a check fails after an image is pushed and before the release is published, the image is unannounced and nothing names it. Leave the exact version tag alone, find the cause, and use a new version if any signed byte must change. Keep the previous release, its digest and its recovery instructions available.

## Signing keys

The keys stay outside every repository, build context, synced folder, log and CI system. A password is typed only at the hidden prompt of OpenSSH or Cosign.

On Windows, [release_key.py](deploy/release/release_key.py) creates the release key in a folder only your account can open, refuses an empty passphrase and proves the key with a test signature before it reports success. `backup <drive>` copies the encrypted key to a separate drive and tests a full restore from that copy. `restore <drive> <fingerprint>` brings it back on another computer and refuses a key with another fingerprint. `check` proves the local key again. None of these commands replaces an existing file.

Create the Cosign key with `cosign generate-key-pair` and a unique password. Keep an encrypted copy of `cosign.key` in independent storage and its password somewhere else. Test that the restored key gives the same public key with `cosign public-key --key`.

Publish the signers file through the release channel and the release key fingerprint through a second channel that the download host does not control. A recipient compares the two.

If a key is lost with its backup, or may have been exposed, stop releasing. Announce the affected fingerprint and versions through the independent channel, replace the key and the signers file, endorse a new Cosign key, and check the affected releases again from their reviewed commits.

Keep a private record for each release: the approvals, the public commit, every digest, both fingerprints, the tool versions and hashes, the rehearsal result, where each file was published and what could not be checked.
