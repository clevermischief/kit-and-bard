"""Fetch a static LGPL build of FFmpeg for the image.

Usage: python deploy/fetch_ffmpeg.py <output directory> [amd64|arm64]

Writes ffmpeg (the program, statically linked, built without --enable-gpl and with
libmp3lame) and ffmpeg-LICENSE.txt. The build and its SHA-256 are pinned here; a mismatch
stops the build. Kit & Bard runs it as a separate program and never links it. Standard
library only.

The builds are the autobuilds of FFmpeg-Builds/FFmpeg-Builds (BtbN/FFmpeg-Builds until it
moved). That project removes daily builds after about two weeks but keeps the last build of
each month for about two years, so pin only a month-end build (release branch, lgpl, not
shared). Pin its SHA-256 and update the version in THIRD_PARTY_NOTICES.md.
"""

import hashlib
import io
import sys
import tarfile
import urllib.request
from pathlib import Path

VERSION = "n8.1.3-1018-g945159fc5b"
RELEASE = (
    "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/autobuild-2026-11-30-12-45/"
)
BUILDS = {
    "amd64": (
        "ffmpeg-n8.1.3-1018-g945159fc5b-linux64-lgpl-8.1",
        "254dbd9798cfd2248168239121a3385f06c6d41919051ebe11a5317c2ac2af5e",
    ),
    "arm64": (
        "ffmpeg-n8.1.3-1018-g945159fc5b-linuxarm64-lgpl-8.1",
        "7bb6b61d7b6883f65ad77a674872e2884cbac6de4537bea9d7c99c99642c207c",
    ),
}


def main(out, arch):
    name, sha256 = BUILDS[arch]
    out.mkdir(parents=True, exist_ok=True)
    with urllib.request.urlopen(RELEASE + name + ".tar.xz", timeout=120) as response:
        raw = response.read(128 << 20)
    digest = hashlib.sha256(raw).hexdigest()
    if digest != sha256:
        raise SystemExit(f"FFmpeg {VERSION} {arch}: SHA-256 {digest}, want {sha256}")
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:xz") as tar:
        for member, target in (
            (f"{name}/bin/ffmpeg", "ffmpeg"),
            (f"{name}/LICENSE.txt", "ffmpeg-LICENSE.txt"),
        ):
            data = tar.extractfile(member)
            if data is None:
                raise SystemExit(f"FFmpeg {VERSION}: {member} missing")
            (out / target).write_bytes(data.read())
    (out / "ffmpeg").chmod(0o755)
    print(f"FFmpeg {VERSION} {arch} verified ({digest}) into {out}")


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3) or (len(sys.argv) == 3 and sys.argv[2] not in BUILDS):
        raise SystemExit(__doc__)
    main(Path(sys.argv[1]), sys.argv[2] if len(sys.argv) == 3 else "amd64")
