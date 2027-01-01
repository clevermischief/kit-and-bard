# Linux helper programs

Kit & Bard runs two separate programs: FFmpeg, which cuts and converts audio for Studio,
and 7-Zip, which makes the encrypted backup. The release image builds both from the
inputs listed in [inputs.sha256](inputs.sha256). Each line there gives a SHA-256 and the
address it was checked against. This directory is the whole recipe.

## What the image build does

[The image recipe](../Dockerfile.release) runs three steps for each platform, `linux/amd64`
and `linux/arm64`, in one pinned Debian builder image.

1. `python deploy/package_helpers.py fetch deploy/helpers/inputs` downloads each input
   that is not yet in that directory and checks every file against its SHA-256. It
   refuses a file that differs and never replaces one. This is the only step with network
   access. `sources` then writes `helper-sources.zip` and `sources.sha256`, its digest.
2. [build.sh](build.sh) compiles the unmodified LAME and FFmpeg releases. FFmpeg links its
   own libraries into the program and loads `libmp3lame.so.0` as a shared library. The
   configuration selects the audio formats and filters Studio uses. It is not a
   general-purpose build.
3. [runtime.sh](runtime.sh) takes the unchanged `7zz` from the official 7-Zip Linux
   archive, copies the loader and the shared libraries both programs need from the
   builder, adds the licence texts and [NOTICE.md](NOTICE.md), and runs both programs as
   an unprivileged user in a root that holds nothing else. It then writes
   `helpers-linux-ARCH.tar.gz`. `package_helpers.py verify` checks that archive before
   the image takes its files.

## What ends up in the image

- `/usr/local/bin/ffmpeg` and `/usr/local/bin/7zz`.
- The loader and shared libraries under `/lib` and, on amd64, `/lib64`.
- `/usr/local/share/ffmpeg/`, `/usr/local/share/7zip/` and `/usr/local/share/helpers/`:
  licence texts, credits, the FFmpeg build configuration, the Debian package versions,
  `inputs.sha256`, and `sources.sha256`, the SHA-256 of the matching `helper-sources.zip`.

## The source archive

`helper-sources.zip` holds this directory, `deploy/package_helpers.py`, the image recipe,
the root `LICENSE` and, in `deploy/helpers/inputs/`, every input except the two official
7-Zip Linux archives. Those two hold programs. Their source is `7z2605-src.tar.xz`. One
input belongs to neither program: the source of Debian's ca-certificates package, whose
certificate list the image recipe copies to `/etc/ssl/certs/ca-certificates.crt`.

Each [release](https://github.com/clevermischief/kit-and-bard/releases) has the archive
among its files. To write it, and the helper programs for this
computer's platform, without building the application, run this from the root of the
source tree or of the extracted archive:

```sh
docker buildx build -f deploy/Dockerfile.release --target helper-package \
  --output type=local,dest=helper-package .
```

`helper-package/` then holds `helper-sources.zip`, `sources.sha256` and
`helpers-linux-ARCH.tar.gz`. Check that `sha256sum -c sources.sha256` passes there, and
that the digest equals `/usr/local/share/helpers/sources.sha256` in the image. Run from
the extracted archive, the first step finds the other inputs in place and downloads only
the two 7-Zip Linux archives.

The files this project wrote here are under the licence in the root `LICENSE`,
AGPL-3.0-only. Each upstream archive keeps its own terms.

## Replacing or changing a component

Change a source tree and pack it again with the same top-level directory. Put the new
archive in `deploy/helpers/inputs/` and its SHA-256 in [inputs.sha256](inputs.sha256), then
build as above. That compiles FFmpeg and LAME again. A compatible shared library can also
replace the installed `libmp3lame.so.0` directly.

To build `7zz` from source, extract `7z2605-src.tar.xz` into a new directory, follow
`DOC/readme.txt` and run `make -f makefile.gcc -j4` in `CPP/7zip/Bundles/Alone2` with GCC
and G++.

For the Debian libraries, run `dpkg-source -x` on the `.dsc` file beside its two source
archives and follow `debian/rules` with the package's build dependencies installed.
Replace the libraries and the loader as one set.

To use a package outside this recipe, extract one `helpers-linux-ARCH.tar.gz` on Linux and
keep the file modes. Copy what is under `ffmpeg-runtime/` to the root of the image,
`ffmpeg` and `7zz` to `/usr/local/bin/`, `7zip-License.txt` to
`/usr/local/share/7zip/License.txt` and `ffmpeg-LICENSE.txt` to
`/usr/local/share/ffmpeg/LICENSE.txt`. A rebuilt program need not match the published one
byte for byte.
