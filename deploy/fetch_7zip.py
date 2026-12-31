"""Fetch the official 7-Zip static Linux build for the image.

Usage: python deploy/fetch_7zip.py <output directory> [amd64|arm64]

Writes 7zz (7-Zip's statically linked 7zzs) and 7zip-License.txt. The release and its
SHA-256 are pinned here; a mismatch stops the build. Standard library only.
"""

import hashlib
import io
import sys
import tarfile
import urllib.request
from pathlib import Path

VERSION = "26.05"
RELEASE = f"https://github.com/ip7z/7zip/releases/download/{VERSION}/"
BUILDS = {
    "amd64": (
        "7z2605-linux-x64.tar.xz",
        "22cf82fcc6eb7474f1d5bb4f02c0f8ebd573a718089d6833dc30f8350a3b232e",
    ),
    "arm64": (
        "7z2605-linux-arm64.tar.xz",
        "0b71f6cfc34669b3bf69f2347efd3429f77020665003a13b9cdc53b784270421",
    ),
}


def main(out, arch):
    archive, sha256 = BUILDS[arch]
    out.mkdir(parents=True, exist_ok=True)
    with urllib.request.urlopen(RELEASE + archive, timeout=60) as response:
        raw = response.read(16 << 20)
    digest = hashlib.sha256(raw).hexdigest()
    if digest != sha256:
        raise SystemExit(f"7-Zip {VERSION} {arch}: SHA-256 {digest}, want {sha256}")
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:xz") as tar:
        for member, name in (("7zzs", "7zz"), ("License.txt", "7zip-License.txt")):
            data = tar.extractfile(member)
            if data is None:
                raise SystemExit(f"7-Zip {VERSION} {arch}: {member} missing")
            (out / name).write_bytes(data.read())
    (out / "7zz").chmod(0o755)
    print(f"7-Zip {VERSION} {arch} verified ({digest}) into {out}")


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3) or (len(sys.argv) == 3 and sys.argv[2] not in BUILDS):
        raise SystemExit(__doc__)
    main(Path(sys.argv[1]), sys.argv[2] if len(sys.argv) == 3 else "amd64")
