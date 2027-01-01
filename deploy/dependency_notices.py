"""Write and check the license texts of the Go modules and npm packages Kit & Bard is built from.

The app serves both files under /legal/ and links them from Settings, beside copies of its
own LICENSE and NOTICE.

    python deploy/dependency_notices.py write    after go.mod or the web lockfile changed
    python deploy/dependency_notices.py check    the tracked files against the pinned versions

`write` copies every text whole from the Go module cache, the Go release go.mod names,
web/node_modules or the Docker volume scripts/npm.sh keeps that folder in, and the Rust
toolchain the card scanner pins. It downloads nothing: a module, package or toolchain that
is not on this computer stops it.
"""

from __future__ import annotations

import argparse
from fnmatch import fnmatchcase
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

import rust_notices

ROOT = Path(__file__).resolve().parent.parent
SERVER = "web/public/legal/third-party-server.txt"
WEB = "web/public/legal/third-party-web.txt"
INVENTORY = "THIRD_PARTY_NOTICES.md"
# Copies of the app's own terms, served beside the two files above.
OWN = {"web/public/legal/license.txt": "LICENSE", "web/public/legal/notice.txt": "NOTICE"}
BAR = "=" * 80
GO_RELEASE, GO_MODULE, NPM, OTHER = (
    "Go standard library and runtime",
    "Go module",
    "npm package",
    "Other",
)
PASSWORDS = f"{OTHER}: common-password list from SecLists"
PATTERNS = f"{OTHER}: card-scan pattern table from OpenCV contrib"
RUST = f"{OTHER}: Rust standard library"
PASSWORD_TEXTS = ("legal/licenses/SecLists-MIT.txt", "legal/licenses/Pwdb-Public-MIT.txt")
PATTERN_TEXTS = ("legal/licenses/Apache-2.0.txt",)
# A text shorter than this cannot be a whole license.
SHORTEST = 400

# Every npm package the production build of web/ takes code, styles or fonts from.
# web/vite.config.ts stops a build that loads a module from a package without a text here.
# The last three never show up as modules of their own: Tailwind's base styles and the
# Paraglide message runtime are written into the app's own files, and Vite adds its preload
# helper to the bundle.
NPM_PACKAGES = (
    "@floating-ui/core",
    "@floating-ui/dom",
    "@floating-ui/utils",
    "@fontsource-variable/fredoka",
    "@fontsource-variable/inter",
    "@fontsource-variable/lora",
    "@fontsource-variable/plus-jakarta-sans",
    "@fontsource/bangers",
    "@fontsource/patrick-hand",
    "@internationalized/date",
    "bits-ui",
    "clsx",
    "esm-env",
    "inline-style-parser",
    "runed",
    "style-to-object",
    "svelte",
    "svelte-toolbelt",
    "swagger-ui-dist",
    "tabbable",
    "tailwindcss",
    "@inlang/paraglide-js",
    "vite",
)

# File names that hold license terms or the credits a license asks to keep.
LICENSE_NAMES = (
    "*licen[sc]e*",
    "copying*",
    "notice*",
    "patents*",
    "authors*",
    "contributors*",
    "copyright*",
    "unlicense*",
    "edl-v*",
    "epl-v*",
)
CODE = (".go", ".c", ".h", ".s", ".js", ".cjs", ".mjs", ".ts", ".json", ".py")
FILE_LINE = re.compile(r"^---- file: (.+) ----$", re.M)
BLOCK = re.compile(rf"^{BAR}\n([^\n]+)\n{BAR}\n", re.M)

SERVER_INTRO = """\
Kit & Bard: license texts of third-party software in the server program

The Kit & Bard server is a Go program. This file holds the license files of the Go
release it is compiled with, of every module its go.mod requires, and of the data from
another project that is compiled into it. A build for one platform links only some of
these modules. Each text is copied whole from the named file of the module at the
version shown. Where a text points to another file, it means a file of that module.

Kit & Bard itself is under AGPL-3.0-only. THIRD_PARTY_NOTICES.md in the source code
lists every third-party part. deploy/dependency_notices.py writes this file.
"""
WEB_INTRO = """\
Kit & Bard: license texts of third-party software in the web app

The web app is built from the npm packages pinned in web/package-lock.json. This file
holds the license files of every package the build takes code, styles or fonts from,
and of two parts from other projects that the card scanner is compiled with: its
pattern table and the Rust standard library. Each text is copied whole from the named
file of the package at the version shown. Where a text points to another file, it
means a file of that package.

Kit & Bard itself is under AGPL-3.0-only. THIRD_PARTY_NOTICES.md in the source code
lists every third-party part. deploy/dependency_notices.py writes this file.
"""
PASSWORDS_NOTE = """\
internal/backup/common-passwords.txt is compiled into the server. It holds the
passwords of 15 to 128 characters from two files of SecLists,
Passwords/Common-Credentials/Pwdb_top-1000000.txt and
100k-most-used-passwords-NCSC.txt (https://github.com/danielmiessler/SecLists).
SecLists took the first from Pwdb-Public (https://github.com/ignis-sec/Pwdb-Public),
where it is named ignis-1M.txt. The license of Pwdb-Public follows that of SecLists.
The second is the list of the 100,000 most used passwords that SecLists credits to
the UK National Cyber Security Centre (NCSC).
"""
PATTERNS_NOTE = """\
The card scanner in the web app is compiled from crates/card-scan-wasm. Its pattern
table, src/patterns.rs, holds the TEBLID-256 parameters of OpenCV contrib 4.x
(modules/xfeatures2d/src/teblid.p256.hpp), rewritten as Rust tuples with whole-number
thresholds. The method is from Iago Suárez, José M. Buenaposada and Luis Baumela,
Revisiting Binary Local Image Description for Resource Limited Devices,
https://doi.org/10.1109/LRA.2021.3107024.
"""
RUST_NOTE = """\
The card scanner in the web app is compiled from crates/card-scan-wasm with the Rust
toolchain its rust-toolchain.toml pins. The compiler links parts of the Rust standard
library into it. The texts below come from that toolchain's own files under
share/doc/rust: what COPYRIGHT-library.html says about the standard library's own files,
the license texts it names, and the license files it holds for each crate the standard
library is built with for wasm32-unknown-unknown.
"""

Files = list[tuple[str, str]]
Component = tuple[str, str, Files]  # title, note, files


def read(path: Path) -> str:
    """A text file as LF lines that end with one line break, otherwise unchanged."""
    try:
        text = path.read_bytes().decode("utf-8-sig")
    except UnicodeDecodeError as error:
        raise ValueError(f"{path} is not UTF-8 text") from error
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    return text if text.endswith("\n") else text + "\n"


def go_requirements(go_mod: str) -> tuple[str, list[tuple[str, str]]]:
    """The Go release and every required module with its version."""
    release, block = "", False
    modules: list[tuple[str, str]] = []
    for raw in go_mod.splitlines():
        words = raw.split("//")[0].split()
        if not words:
            continue
        if words[0] in ("replace", "exclude"):
            raise ValueError(f"go.mod: '{words[0]}' is not supported here")
        if words[0] == "go" and len(words) == 2:
            release = words[1]
        elif words == ["require", "("]:
            block = True
        elif block and words == [")"]:
            block = False
        elif block and len(words) == 2:
            modules.append((words[0], words[1]))
        elif words[0] == "require" and len(words) == 3:
            modules.append((words[1], words[2]))
    if not release or not modules:
        raise ValueError("go.mod: no Go release or no required module")
    return release, sorted(modules)


def cache_folder(module: str, version: str) -> str:
    """The module cache writes a capital letter as '!' and its small letter."""
    return re.sub(r"[A-Z]", lambda letter: "!" + letter.group().lower(), f"{module}@{version}")


def license_files(folder: Path, nested: bool) -> Files:
    """Each license file with its text. Texts that are the same share one entry."""
    by_text: dict[str, list[str]] = {}
    paths = folder.rglob("*") if nested else folder.iterdir()
    for path in sorted(paths, key=lambda p: (len(p.parts), p.as_posix().lower())):
        inner = path.relative_to(folder)
        name = path.name.lower()
        if any(part in ("testdata", "node_modules") or part[0] in "._" for part in inner.parts):
            continue
        if not any(fnmatchcase(name, glob) for glob in LICENSE_NAMES) or name.endswith(CODE):
            continue
        if path.is_file():
            by_text.setdefault(read(path), []).append(inner.as_posix())
    if not by_text:
        raise ValueError(f"no license file in {folder}")
    return [(", ".join(names), text) for text, names in by_text.items()]


def go_components(repo: Path, go_root: Path, module_cache: Path) -> list[Component]:
    release, modules = go_requirements(read(repo / "go.mod"))
    version = go_root / "VERSION"
    installed = read(version).split()[0] if version.is_file() else "nothing"
    if installed != f"go{release}":
        raise ValueError(f"{go_root} holds {installed}, and go.mod names go{release}")
    found: list[Component] = [
        (f"{GO_RELEASE}: go{release}", "", license_files(go_root, nested=False))
    ]
    for module, version_name in modules:
        folder = module_cache / cache_folder(module, version_name)
        if not folder.is_dir():
            raise ValueError(f"{module} {version_name} is not in the Go module cache")
        files = license_files(folder, nested=True)
        found.append((f"{GO_MODULE}: {module} {version_name}", "", files))
    texts = [(name, read(repo / name)) for name in PASSWORD_TEXTS]
    found.append((PASSWORDS, PASSWORDS_NOTE, texts))
    return found


def locked_versions(repo: Path, packages: tuple[str, ...]) -> dict[str, str]:
    lock = json.loads(read(repo / "web/package-lock.json"))["packages"]
    missing = [name for name in packages if f"node_modules/{name}" not in lock]
    if missing:
        raise ValueError(f"web/package-lock.json does not hold {', '.join(missing)}")
    return {name: lock[f"node_modules/{name}"]["version"] for name in packages}


def rust_title(repo: Path) -> str:
    return f"{RUST} {rust_notices.pinned(repo)} in the card scanner"


def npm_components(
    repo: Path, node_modules: Path, rust: Path, packages: tuple[str, ...]
) -> list[Component]:
    found: list[Component] = []
    for name, version in sorted(locked_versions(repo, packages).items()):
        folder = node_modules / name
        manifest = folder / "package.json"
        installed = json.loads(read(manifest))["version"] if manifest.is_file() else "nothing"
        if installed != version:
            raise ValueError(f"{folder} holds {installed}, and the lockfile pins {version}")
        found.append((f"{NPM}: {name} {version}", "", license_files(folder, nested=False)))
    texts = [(name, read(repo / name)) for name in PATTERN_TEXTS]
    found.append((PATTERNS, PATTERNS_NOTE, texts))
    found.append((rust_title(repo), RUST_NOTE, rust_notices.files(rust)))
    return found


def render(intro: str, components: list[Component]) -> str:
    out = [intro, "\nContents\n\n", *(f"  {title}\n" for title, _, _ in components)]
    for title, note, files in components:
        out.append(f"\n{BAR}\n{title}\n{BAR}\n")
        if note:
            out.append(f"\n{note}")
        for name, text in files:
            if BAR in text.splitlines() or FILE_LINE.search(text):
                raise ValueError(f"{title}: {name} holds a line this file uses as a separator")
            out.append(f"\n---- file: {name} ----\n\n{text}")
    return "".join(out)


def sections(document: str) -> dict[str, dict[str, str]]:
    """What render wrote, as title -> file name -> text."""
    # A line break follows every text but the last one, so add it there too.
    parts = BLOCK.split(document + "\n")
    found: dict[str, dict[str, str]] = {}
    for title, body in zip(parts[1::2], parts[2::2], strict=True):
        if title in found:
            raise ValueError(f"two sections are named {title}")
        pieces = FILE_LINE.split(body)
        found[title] = {
            name: text.removeprefix("\n\n").removesuffix("\n")
            for name, text in zip(pieces[1::2], pieces[2::2], strict=True)
        }
    return found


def go_environment(repo: Path) -> tuple[Path, Path]:
    """The Go release go.mod selects and the module cache, without any download."""
    go = shutil.which("go")
    if not go:
        raise ValueError("the go command is not on PATH")
    run = subprocess.run(
        [go, "env", "-json", "GOROOT", "GOMODCACHE"],
        cwd=repo,
        env={**os.environ, "GOPROXY": "off"},
        capture_output=True,
        text=True,
        timeout=60,
    )
    if run.returncode != 0:
        raise ValueError(f"go env failed: {run.stderr.strip()}")
    values = json.loads(run.stdout)
    return Path(values["GOROOT"]), Path(values["GOMODCACHE"])


def copy_from_volume(repo: Path, packages: tuple[str, ...], target: Path) -> None:
    """Copy the packages' license files out of the Docker volume scripts/npm.sh uses."""
    pinned = r'^IMAGE="([^"\s]+@sha256:[0-9a-f]{64})"$'
    image = re.search(pinned, read(repo / "scripts/npm.sh"), re.M)
    docker = shutil.which("docker")
    if not image or not docker:
        raise ValueError("web/node_modules is empty, and Docker or the pinned image is missing")
    if not all(re.fullmatch(r"(@[a-z0-9._-]+/)?[a-z0-9._-]+", name) for name in packages):
        raise ValueError("a package name holds a character npm does not allow")
    volume = os.environ.get("KB_NODE_MODULES_VOLUME", "").strip() or "kitandbard-node-modules"
    names = " -o ".join(f"-iname '{glob}'" for glob in ("package.json", *LICENSE_NAMES))
    find = f"find {' '.join(packages)} -maxdepth 1 -type f \\( {names} \\) -print0"
    run = subprocess.run(
        [docker, "run", "--rm", "--pull", "never", "--network", "none"]
        + ["-v", f"{volume}:/modules:ro", "-w", "/modules", image.group(1)]
        + ["sh", "-c", f"{find} | tar --null -T - -cf -"],
        capture_output=True,
        timeout=180,
    )
    if run.returncode != 0:
        raise ValueError(f"reading {volume} failed: {run.stderr.decode(errors='replace').strip()}")
    with tarfile.open(fileobj=io.BytesIO(run.stdout)) as archive:
        archive.extractall(target, filter="data")


def write_server(repo: Path, go_root: Path, module_cache: Path) -> None:
    text = render(SERVER_INTRO, go_components(repo, go_root, module_cache))
    (repo / SERVER).parent.mkdir(parents=True, exist_ok=True)
    (repo / SERVER).write_bytes(text.encode())


def write_web(
    repo: Path, node_modules: Path, rust: Path, packages: tuple[str, ...] = NPM_PACKAGES
) -> None:
    text = render(WEB_INTRO, npm_components(repo, node_modules, rust, packages))
    (repo / WEB).parent.mkdir(parents=True, exist_ok=True)
    (repo / WEB).write_bytes(text.encode())


def write_own(repo: Path) -> None:
    """The app's own terms, as the app serves them."""
    for served, source in OWN.items():
        (repo / served).parent.mkdir(parents=True, exist_ok=True)
        (repo / served).write_bytes(read(repo / source).encode())


def compare(
    repo: Path, name: str, expected: set[str], copies: dict[str, tuple[str, ...]]
) -> list[str]:
    """Titles that are missing, left over or cut short, and copies that no longer agree."""
    if not (repo / name).is_file():
        return [f"{name} is missing"]
    try:
        held = sections(read(repo / name))
    except ValueError as error:
        return [f"{name}: {error}"]
    found = [f"{name} has no license text for {title}" for title in sorted(expected - set(held))]
    found += [
        f"{name} holds a text for {title}, which is not pinned"
        for title in sorted(set(held) - expected)
    ]
    found += [
        f"{name}: the text for {title} is missing or cut short"
        for title, files in sorted(held.items())
        if sum(len(text.strip()) for text in files.values()) < SHORTEST
    ]
    for title, sources in copies.items():
        for source in sources:
            if title in held and held[title].get(source) != read(repo / source):
                found.append(f"{name}: the text for {title} differs from {source}")
    return found


def problems(repo: Path = ROOT, packages: tuple[str, ...] = NPM_PACKAGES) -> list[str]:
    """Every way the tracked texts and the inventory disagree with the pinned versions."""
    release, modules = go_requirements(read(repo / "go.mod"))
    server = {f"{GO_RELEASE}: go{release}", PASSWORDS}
    server |= {f"{GO_MODULE}: {module} {version}" for module, version in modules}
    found = compare(repo, SERVER, server, {PASSWORDS: PASSWORD_TEXTS})
    try:
        versions = locked_versions(repo, packages)
    except ValueError as error:
        return [*found, str(error)]
    web = {PATTERNS, rust_title(repo)}
    web |= {f"{NPM}: {name} {version}" for name, version in versions.items()}
    found += compare(repo, WEB, web, {PATTERNS: PATTERN_TEXTS})
    found += [
        f"{served} is not a copy of {source}"
        for served, source in OWN.items()
        if not (repo / served).is_file() or read(repo / served) != read(repo / source)
    ]
    runtime = json.loads(read(repo / "web/package.json")).get("dependencies", {})
    found += [
        f"web/package.json depends on {name}, which NPM_PACKAGES does not list"
        for name in sorted(set(runtime) - set(packages))
    ]
    inventory = read(repo / INVENTORY).splitlines()
    for name, version in [*modules, *sorted(versions.items())]:
        if not any(f"`{name}`" in line and f"`{version}`" in line for line in inventory):
            found.append(f"{INVENTORY} does not list `{name}` at `{version}`")
    return found


def main() -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("action", choices=("write", "check"))
    parser.add_argument("--only", choices=("server", "web"), help="write one of the two files")
    args = parser.parse_args()
    try:
        if args.action == "write" and args.only != "web":
            write_server(ROOT, *go_environment(ROOT))
        if args.action == "write" and args.only != "server":
            with tempfile.TemporaryDirectory() as scratch:
                node_modules = ROOT / "web/node_modules"
                if not (node_modules / NPM_PACKAGES[0] / "package.json").is_file():
                    node_modules = Path(scratch)
                    copy_from_volume(ROOT, NPM_PACKAGES, node_modules)
                write_web(ROOT, node_modules, rust_notices.installed(ROOT))
        if args.action == "write":
            write_own(ROOT)
        found = problems()
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        print(f"ERROR: {error}", file=sys.stderr)
        return 1
    for line in found:
        print(f"ERROR: {line}", file=sys.stderr)
    if not found:
        print(f"{SERVER} and {WEB} agree with the pinned versions.")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
