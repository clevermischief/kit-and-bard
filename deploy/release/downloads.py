"""Prepare or verify the release downloads of one reviewed public commit.

Usage: python -B deploy/release/downloads.py source <version> <full commit> <folder>
       python -B deploy/release/downloads.py prepare <version> <full commit> <helper package>
           <new folder outside the checkout>
       python -B deploy/release/downloads.py verify <version> <full commit> <folder>
           --signers <trusted signers file>

A release has two downloads: the source archive and helper-sources.zip. Each gets a
.sha256 file. The release key signs those two small files by hand, which adds a
.sha256.sig beside each. source and prepare need no key. verify needs only the public
signers file. Standard library only, Python 3.11 or newer.
"""

import argparse
import io
from pathlib import Path
import re
import subprocess
import tarfile

import verify_image
from verify_image import BUNDLE, HELPER_SOURCES, PUBLIC, RECORD, VERSION, sha

NAMESPACE = "release@kitandbard.com"
ROOT = Path(__file__).resolve().parents[2]
# A release folder may also hold the image verification files. Nothing else belongs there.
IMAGE_FILES = {PUBLIC, PUBLIC + ".sig", RECORD, RECORD + ".sig", BUNDLE}


def git(root: Path, *args: str) -> bytes:
    return subprocess.check_output(["git", *args], cwd=root)


def source_name(version: str) -> str:
    return f"kit-and-bard-{version}-src.tar.gz"


def candidate(root: Path, version: str, revision: str) -> None:
    """Refuse anything but a clean checkout of the public source at the reviewed commit."""
    if not VERSION.fullmatch(version):
        raise ValueError("Use a semantic version without a leading v, for example 0.1.0")
    head = git(root, "rev-parse", "HEAD").decode().strip()
    if not re.fullmatch("[0-9a-f]{40}", revision) or head != revision:
        raise ValueError("Check out the reviewed full public commit")
    # The exported public tree has no export tool. Its presence means a development tree.
    if (
        git(root, "status", "--porcelain", "--untracked-files=all")
        or (root / "tools" / "release_tree.py").exists()
    ):
        raise ValueError("Use a clean checkout of the public source")
    changelog = (root / "CHANGELOG.md").read_text(encoding="utf-8").splitlines()
    heading = next((line for line in changelog if line.startswith("## ")), "")
    if not heading.startswith(f"## [{version}]"):
        raise ValueError(f"The first changelog heading must be for {version}")


def checksum(name: str, data: bytes) -> bytes:
    return f"{sha(data)}  {name}\n".encode("ascii")


def source_archive(root: Path, version: str, revision: str) -> bytes:
    """The one source archive recipe. The archive records the commit it was made from."""
    prefix = f"--prefix=kit-and-bard-{version}/"
    return git(root, "archive", "--format=tar.gz", prefix, revision)


def check_paths(actual: set[str], expected: set[str]) -> None:
    if actual != expected:
        raise ValueError(f"Missing or unexpected files: {sorted(actual ^ expected)}")


def check_source(root: Path, data: bytes, version: str, revision: str) -> None:
    """Every file of the commit, and nothing else, with the bytes of the clean checkout."""
    prefix = f"kit-and-bard-{version}/"
    tree = {}
    for row in git(root, "ls-tree", "-r", "-z", revision).split(b"\0"):
        if row:
            meta, name = row.split(b"\t", 1)
            tree[prefix + name.decode()] = meta.split()[0]
    found = {}
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        for entry in archive:
            stream = archive.extractfile(entry) if entry.isfile() else None
            if entry.isdir():
                continue
            if stream is None or entry.name in found:
                raise ValueError(f"Unexpected archive entry {entry.name}")
            found[entry.name] = (entry.mode, stream.read())
        if archive.pax_headers.get("comment") != revision:
            raise ValueError("The source archive names another commit")
    check_paths(set(found), set(tree))
    for name, (mode, content) in found.items():
        if bool(mode & 0o100) != (tree[name] == b"100755"):
            raise ValueError(f"Incorrect mode for {name}")
        if content != (root / name.removeprefix(prefix)).read_bytes():
            raise ValueError(f"Source mismatch for {name}")


def verify_digest(folder: Path, name: str, data: bytes, signers: Path) -> None:
    """The checksum file must name this file and these bytes, and carry the release signature."""
    expected = checksum(name, data)
    if (folder / (name + ".sha256")).read_bytes() != expected:
        raise ValueError(f"Incorrect filename or checksum for {name}")
    verify_image.check_signature(signers, NAMESPACE, expected, folder / (name + ".sha256.sig"))


def write_pair(folder: Path, name: str, data: bytes) -> None:
    for path, content in ((name, data), (name + ".sha256", checksum(name, data))):
        with (folder / path).open("xb") as stream:
            stream.write(content)


def write_source(root: Path, version: str, revision: str, folder: Path) -> None:
    candidate(root, version, revision)
    archive = source_archive(root, version, revision)
    check_source(root, archive, version, revision)
    folder.mkdir(parents=True, exist_ok=True)
    write_pair(folder, source_name(version), archive)


def prepare(root: Path, version: str, revision: str, package: Path, folder: Path) -> None:
    """Write the four unsigned files into a new folder. No key is needed or touched."""
    if folder.exists():
        raise FileExistsError(f"{folder} exists. Use a new folder.")
    helper = (package / HELPER_SOURCES).read_bytes()
    if (package / "sources.sha256").read_bytes() != checksum(HELPER_SOURCES, helper):
        raise ValueError("helper-sources.zip differs from the digest its build recorded")
    write_source(root, version, revision, folder)
    write_pair(folder, HELPER_SOURCES, helper)


def verify(root: Path, version: str, revision: str, folder: Path, signers: Path) -> None:
    """Check the six files: both downloads, their checksums and their release signatures."""
    candidate(root, version, revision)
    names = (source_name(version), HELPER_SOURCES)
    expected = {name + suffix for name in names for suffix in ("", ".sha256", ".sha256.sig")}
    check_paths({path.name for path in folder.iterdir()} - IMAGE_FILES, expected)
    for name in names:
        data = (folder / name).read_bytes()
        verify_digest(folder, name, data, signers)
        if name != HELPER_SOURCES:
            check_source(root, data, version, revision)


def main() -> None:
    parser = argparse.ArgumentParser(description="Prepare or verify the release downloads.")
    parser.add_argument("action", choices=["source", "prepare", "verify"])
    parser.add_argument("version", help="version without a leading v")
    parser.add_argument("commit", help="full public commit reviewed for this version")
    parser.add_argument("paths", type=Path, nargs="+", help="see the usage at the top")
    parser.add_argument("--signers", type=Path, help="trusted release signers file")
    args = parser.parse_args()
    folder = args.paths[-1].resolve()
    wanted = 2 if args.action == "prepare" else 1
    if len(args.paths) != wanted or (args.action == "verify") != bool(args.signers):
        parser.error("Check the arguments. Supply --signers only and always for verify.")
    if args.action == "source":
        write_source(ROOT, args.version, args.commit, folder)
        print("Wrote", source_name(args.version), "for", args.commit)
        return
    if folder.is_relative_to(ROOT):
        parser.error("Use a folder outside the checkout")
    if args.action == "prepare":
        prepare(ROOT, args.version, args.commit, args.paths[0].resolve(strict=True), folder)
        print("Prepared unsigned downloads for review", args.commit)
        return
    signers = args.signers.resolve(strict=True)
    if signers.is_relative_to(folder):
        parser.error("Keep the trusted signers file outside the downloads")
    verify(ROOT, args.version, args.commit, folder, signers)
    print("Verified the source archive and helper sources against", args.commit)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(f"Stopped. {error}")
