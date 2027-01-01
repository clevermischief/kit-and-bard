"""Check the Linux helper inputs, write their source archive and check a built package.

Usage: python deploy/package_helpers.py fetch <cache>
       python deploy/package_helpers.py sources <cache> <output directory>
       python deploy/package_helpers.py verify <helpers-linux-ARCH.tar.gz> <amd64|arm64> <sources.sha256>

Only fetch uses the network. The release image recipe runs all three; see helpers/README.md.
Standard library only, Python 3.11 or newer.
"""

import argparse
import hashlib
from pathlib import Path
import re
import shutil
import tarfile
import tempfile
import urllib.request
import zipfile

HERE = Path(__file__).resolve().parent
RECIPE = HERE / "helpers"
RECIPE_FILES = ("NOTICE.md", "README.md", "inputs.sha256", "build.sh", "runtime.sh")
SOURCES = "helper-sources.zip"
SHARE = "ffmpeg-runtime/usr/local/share/"
# The ELF machine number and the loader of each target.
TARGETS = {"amd64": (62, "lib64/ld-linux-x86-64.so.2"), "arm64": (183, "lib/ld-linux-aarch64.so.1")}
PIN = re.compile(r"([0-9a-f]{64})  (https://\S+/([\w.+~-]+))")

Pin = tuple[str, str, str]


def digest(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def pins(listing: Path) -> list[Pin]:
    """Each line holds a SHA-256, an HTTPS address and, at its end, the file name."""
    found: list[Pin] = []
    for line in listing.read_text(encoding="utf-8").splitlines():
        match = PIN.fullmatch(line)
        if match is None:
            raise ValueError(f"Invalid input line: {line}")
        found.append((match[1], match[2], match[3]))
    names = [name for _, _, name in found]
    if not names or len(set(names)) != len(names):
        raise ValueError("The input list is empty or names a file twice")
    return found


def download(url: str, expected: str, path: Path) -> None:
    """Keep a download only when it is complete and matches its pin."""
    with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
        part = Path(tmp) / path.name
        try:
            with urllib.request.urlopen(url, timeout=90) as response:
                if not response.url.startswith("https://"):
                    raise ValueError(f"{path.name}: redirected away from HTTPS")
                with part.open("xb") as dest:
                    shutil.copyfileobj(response, dest)
        except OSError as error:
            raise ValueError(f"{path.name}: download failed: {error}") from error
        if digest(part) != expected:
            raise ValueError(f"{path.name}: download SHA-256 mismatch")
        part.rename(path)


def inputs(cache: Path, pinned: list[Pin], *, fetch: bool = False) -> list[Path]:
    """Never trust a file because it is already in the cache."""
    paths: list[Path] = []
    for expected, url, name in pinned:
        path = cache / name
        if fetch and not path.exists():
            download(url, expected, path)
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"{name}: missing from {cache}")
        if digest(path) != expected:
            raise ValueError(f"{name}: cached SHA-256 mismatch")
        paths.append(path)
    return paths


def sources(archives: list[Path], output: Path) -> str:
    """Take a positive list. The Linux 7-Zip archives hold programs, not source."""
    files = [HERE.parent / "LICENSE", HERE / "Dockerfile.release", Path(__file__).resolve()]
    files += [RECIPE / name for name in RECIPE_FILES]
    entries = [(path.relative_to(HERE.parent).as_posix(), path) for path in files]
    entries += [
        (f"deploy/helpers/inputs/{path.name}", path)
        for path in archives
        if "-linux-" not in path.name
    ]
    with zipfile.ZipFile(output, "x") as archive:
        for name, path in entries:
            # A fixed date, system and mode: the same files give the same archive anywhere.
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o644 << 16
            archive.writestr(info, path.read_bytes())
    return f"{digest(output)}  {SOURCES}\n"


def write_sources(cache: Path, output: Path, pinned: list[Pin]) -> str:
    """Write the archive and its digest line only from a complete, checked cache."""
    archives = inputs(cache, pinned)
    output.mkdir(parents=True, exist_ok=True)
    line = sources(archives, output / SOURCES)
    (output / "sources.sha256").write_bytes(line.encode())
    return line


def required_files(arch: str) -> tuple[set[str], set[str]]:
    """The programs that must run, and everything a package must hold."""
    programs = {"7zz", "ffmpeg", "ffmpeg-runtime/" + TARGETS[arch][1]}
    notices = {
        "7zip-License.txt",
        "ffmpeg-LICENSE.txt",
        SHARE + "7zip/unRarLicense.txt",
        SHARE + "ffmpeg/config.h",
        SHARE + "helpers/NOTICE.md",
        SHARE + "helpers/GCC-copyright",
        SHARE + "helpers/ca-certificates-copyright",
        SHARE + "helpers/glibc-copyright",
        SHARE + "helpers/LAME-COPYING",
        SHARE + "helpers/sources.sha256",
    }
    if arch == "arm64":
        # Only the upstream arm64 7zz needs libdl.
        notices.add("ffmpeg-runtime/lib/aarch64-linux-gnu/libdl.so.2")
    return programs, programs | notices


def verify(path: Path, arch: str, source_line: bytes) -> None:
    """Refuse a package for another target, without its notices or from other sources."""
    machine = TARGETS[arch][0]
    programs, required = required_files(arch)
    with tarfile.open(path, "r:gz") as archive:
        for member in archive:
            if member.isdir():
                continue
            name = member.name.removeprefix("./")
            stream = archive.extractfile(member) if member.isfile() else None
            if stream is None or not member.size:
                raise ValueError(f"Invalid file {name}")
            if name in programs and not member.mode & 0o111:
                raise ValueError(f"{name} must be executable")
            if name in programs or ".so." in name:
                header = stream.read(20)
                if (
                    header[:6] != b"\x7fELF\x02\x01"
                    or int.from_bytes(header[18:20], "little") != machine
                ):
                    raise ValueError(f"{name} must be Linux {arch}")
            if name == SHARE + "helpers/sources.sha256" and stream.read() != source_line:
                raise ValueError("Mismatched source archive")
            required.discard(name)
    if required:
        raise ValueError(f"Missing helper materials: {sorted(required)}")


def main() -> None:
    parser = argparse.ArgumentParser(description="See deploy/helpers/README.md.")
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("fetch").add_argument("cache", type=Path)
    make = commands.add_parser("sources")
    make.add_argument("cache", type=Path)
    make.add_argument("output", type=Path)
    check = commands.add_parser("verify")
    check.add_argument("package", type=Path)
    check.add_argument("arch", choices=TARGETS)
    check.add_argument("sources", type=Path)
    args = parser.parse_args()
    try:
        if args.action == "verify":
            verify(args.package, args.arch, args.sources.read_bytes())
            print(f"{args.package.name} verified for linux/{args.arch}")
            return
        pinned = pins(RECIPE / "inputs.sha256")
        if args.action == "fetch":
            args.cache.mkdir(parents=True, exist_ok=True)
            inputs(args.cache, pinned, fetch=True)
            print(f"{len(pinned)} helper inputs verified in {args.cache}")
        else:
            print(write_sources(args.cache, args.output, pinned), end="")
    except (ValueError, OSError, tarfile.TarError) as error:
        raise SystemExit(f"{error}") from error


if __name__ == "__main__":
    main()
