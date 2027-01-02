"""Run the release check of the install guide exactly as the guide gives it.

Usage: python3 -B deploy/release/guide_check.py fetch <new folder>
       python3 -B deploy/release/guide_check.py run <folder>

fetch downloads what the guide tells a reader to get: the signers file from the release
key page, every file of the release the guide names, its release notes, and the pinned
Cosign program. run takes each command out of INSTALL.md and runs it unchanged in that
folder, apart from the changes the guide itself names: the file name for the helper
sources, hub in place of ghcr, and python in place of python3 on Windows. It ends by
changing one byte of the archive, which the guide's command must then refuse.
Standard library only.
"""

import argparse
from collections.abc import Callable
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import textwrap
import urllib.request

from image_cosign import BINARIES

ROOT = Path(__file__).resolve().parents[2]
REPOSITORY = "clevermischief/kit-and-bard"
API = f"https://api.github.com/repos/{REPOSITORY}/releases/tags/"
DOWNLOADS = f"https://github.com/{REPOSITORY}/releases/download/"
SIGNERS = "kitandbard_allowed_signers"
SIGNERS_URL = f"https://kitandbard.com/release-key/{SIGNERS}"
COSIGN = "https://github.com/sigstore/cosign/releases/download/v3.1.7/"
# What the guide says in words. The check follows these sentences, so it stops if one goes.
SAID = (
    "Use the same command with `file=helper-sources.zip`",
    "Leave out the last line and the `&&` before it.",
    "Use `hub` in place of `ghcr` for Docker Hub.",
    "use `python` in place of `python3`",
)

Shell = Callable[[str, Path], int]
Get = Callable[[str], bytes]


def steps(text: str, windows: bool) -> dict[str, str]:
    """The commands of the guide's release check, and the version they name."""
    section = text.split("\n## Verify a release\n", 1)[-1].split("\n## ", 1)[0]
    found = re.findall(r"^( *)```sh\n(.*?)^\1```", section, flags=re.S | re.M)
    blocks = [textwrap.dedent(body) for _, body in found]
    fingerprint = re.findall(r"`(ssh-keygen -l -f [^`]+)`", section)
    missing = [sentence for sentence in SAID if sentence not in section]
    if len(blocks) != 2 or len(fingerprint) != 1 or missing:
        raise ValueError(f"The guide's release check changed. Read it again: {missing or blocks}")
    source, image = blocks
    named = re.match(
        r"file=kit-and-bard-(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)-src\.tar\.gz\n", source
    )
    lines = source.rstrip("\n").split("\n")
    if not named or not lines[-2].endswith(" &&") or image.count(" ghcr ") != 1:
        raise ValueError("The guide's commands no longer fit the changes it describes")
    helper = "\n".join(["file=helper-sources.zip", *lines[1:-2], lines[-2].removesuffix(" &&")])
    if windows:
        if not image.startswith("python3 "):
            raise ValueError("The guide's image command no longer starts with python3")
        image = "python " + image.removeprefix("python3 ")
    return {
        "version": named[1],
        "fingerprint": fingerprint[0],
        "source": source,
        "helper": helper + "\n",
        "ghcr": image,
        "hub": image.replace(" ghcr ", " hub "),
    }


def get(url: str) -> bytes:
    headers = {"User-Agent": "kit-and-bard-guide-check"}
    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
    # The token raises the request limit of the API. No other host ever receives it.
    if token and url.startswith("https://api.github.com/"):
        headers["Authorization"] = f"Bearer {token}"
    with urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=120) as reply:
        return reply.read()


def fetch(folder: Path, guide: str, windows: bool, read: Get = get) -> None:
    """Download the signers file, the release files, the release notes and Cosign."""
    version = steps(guide, windows)["version"]
    release = folder / "release"
    release.mkdir(parents=True)
    (folder / "bin").mkdir()
    (release / SIGNERS).write_bytes(read(SIGNERS_URL))
    published = json.loads(read(f"{API}v{version}"))
    (folder / "notes.md").write_text(published.get("body") or "", encoding="utf-8")
    prefix = f"{DOWNLOADS}v{version}/"
    for asset in published["assets"]:
        name, url = asset["name"], asset["browser_download_url"]
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", name) or url != prefix + name:
            raise ValueError(f"Unexpected release file: {name} at {url}")
        (release / name).write_bytes(read(url))
    name = "cosign-windows-amd64.exe" if windows else "cosign-linux-amd64"
    program = read(COSIGN + name)
    if hashlib.sha256(program).hexdigest() != BINARIES[name]:
        raise ValueError(f"{name} is not the pinned Cosign program")
    target = folder / "bin" / ("cosign.exe" if windows else "cosign")
    target.write_bytes(program)
    target.chmod(0o755)
    print(f"Fetched {len(published['assets'])} files of v{version}, the signers file and Cosign")


def bash(script: str, folder: Path) -> int:
    """Run one block as a reader would paste it: in Bash, in the folder with the downloads."""
    shell = shutil.which("bash")
    if not shell:
        raise ValueError("Bash is needed. On Windows, run this from Git Bash")
    env = {**os.environ, "PATH": f"{folder.parent / 'bin'}{os.pathsep}{os.environ['PATH']}"}
    return subprocess.run([shell, "-c", script], cwd=folder, env=env).returncode


def run(folder: Path, guide: str, windows: bool, shell: Shell = bash) -> None:
    """Follow the guide's three steps, then require that a changed archive is refused."""
    commands = steps(guide, windows)
    release = folder / "release"
    printed = subprocess.run(
        commands["fingerprint"].split(), cwd=release, capture_output=True, text=True
    ).stdout
    shown = re.search(r"SHA256:[A-Za-z0-9+/]{43}", printed)
    notes = (folder / "notes.md").read_text(encoding="utf-8")
    if not shown or shown[0] not in notes:
        raise ValueError("The signers file's fingerprint is not the one in the release notes")
    print(f"Step 1: the release notes name {shown[0]}", flush=True)
    for step in ("source", "helper", "ghcr", "hub"):
        print(f"\n{step}, as the guide gives it:\n{commands[step]}", flush=True)
        if shell(commands[step], release):
            raise ValueError(f"The guide's command for {step} failed")
    archive = release / f"kit-and-bard-{commands['version']}-src.tar.gz"
    if not (
        release / f"kit-and-bard-{commands['version']}/deploy/release/verify_image.py"
    ).is_file():
        raise ValueError("The guide's command did not unpack the source archive")
    with archive.open("ab") as handle:
        handle.write(b"x")
    print("\nOne byte added to the archive. The guide's command must now fail:", flush=True)
    if shell(commands["source"], release) == 0:
        raise ValueError("The guide's command accepted a changed archive")
    print("\nThe guide's release check passed as written, and refused a changed archive")


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Run the release check of the install guide as the guide gives it."
    )
    parser.add_argument("action", choices=("fetch", "run"))
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    guide = (ROOT / "INSTALL.md").read_text(encoding="utf-8")
    try:
        {"fetch": fetch, "run": run}[args.action](args.folder.resolve(), guide, os.name == "nt")
    except (ValueError, KeyError, OSError) as error:
        print(f"Guide check failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
