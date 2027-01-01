"""The license notices of the Rust standard library, read from a Rust toolchain's own document.

The card scanner is compiled to WebAssembly, and the compiler links parts of the standard
library into it. Every toolchain holds share/doc/rust/COPYRIGHT-library.html, which gives the
terms of the standard library's own files and of each crate it is built with, and a licenses
folder with the texts those terms name. This module turns the parts for the scanner's target
into plain text. It downloads nothing. Standard library only.
"""

from __future__ import annotations

import html
import os
from pathlib import Path
import re
import shutil
import subprocess

CRATE = "crates/card-scan-wasm"
TARGET = "wasm32-unknown-unknown"
DOCUMENT = "share/doc/rust/COPYRIGHT-library.html"
OWN = "COPYRIGHT-library.html"
CHANNEL = re.compile(r'^channel = "(\d+\.\d+\.\d+)"$', re.M)
OWN_FILES = re.compile(r'<h2 id="short-version">(.*?)<h2 id="out-of-tree-dependencies">', re.S)
PACKAGE = re.compile(r"<h3>\N{PACKAGE} ([^<]+)</h3>")
TERMS = re.compile(r"<b>License:</b>([^<]+)<")
NOTICE = re.compile(r"<summary><code>([^<]+)</code></summary>\s*<pre>(.*?)</pre>", re.S)
BLOCK = re.compile(r"(?i)</?(?:p|div|h[1-6]|li|ul|ol|br|pre)\b[^>]*>")
IDENTIFIER = re.compile(r"[A-Za-z0-9][A-Za-z0-9.+-]*")
WORDS = ("OR", "AND", "WITH")

Files = list[tuple[str, str]]


def pinned(repo: Path) -> str:
    """The toolchain version the scanner is compiled with."""
    found = CHANNEL.search((repo / CRATE / "rust-toolchain.toml").read_text(encoding="utf-8"))
    if not found:
        raise ValueError(f"{CRATE}/rust-toolchain.toml names no exact toolchain version")
    return found[1]


def plain(fragment: str) -> str:
    """The words of a piece of HTML, one block to a paragraph."""
    text = html.unescape(re.sub(r"<[^>]+>", "", BLOCK.sub("\n", fragment)))
    lines = [" ".join(line.split()) for line in text.splitlines()]
    return re.sub(r"\n{3,}", "\n\n", "\n".join(lines)).strip() + "\n"


def whole(text: str) -> str:
    """A license file as the document holds it, with LF lines and one line break at its end."""
    text = html.unescape(text).replace("\r\n", "\n").replace("\r", "\n")
    return text.strip("\n") + "\n"


def library_crates(root: Path) -> set[str]:
    """The crates of the standard library for the scanner's target, as Rust spells them."""
    folder = root / "lib/rustlib" / TARGET / "lib"
    names = {re.sub(r"-[0-9a-f]+$", "", path.stem)[3:] for path in folder.glob("lib*.rlib")}
    if "core" not in names:
        raise ValueError(f"{root} holds no standard library for {TARGET}")
    return names


def files(root: Path) -> Files:
    """The standard library's own terms, the texts they name and each crate's license files."""
    document = root / DOCUMENT
    if not document.is_file():
        raise ValueError(f"{document} is missing")
    text = document.read_text(encoding="utf-8")
    own = OWN_FILES.search(text)
    pieces = PACKAGE.split(text)
    if not own or len(pieces) < 3:
        raise ValueError(f"{document} does not have the parts this tool reads")
    crates = library_crates(root)
    by_text: dict[str, list[str]] = {}
    listed: list[str] = []
    for name, body in zip(pieces[1::2], pieces[2::2], strict=True):
        if re.sub(r"-\d[\w.+-]*$", "", name).replace("-", "_") not in crates:
            continue
        terms, notices = TERMS.search(body), NOTICE.findall(body)
        if not terms or not notices:
            raise ValueError(f"{document} gives no license file for {name}")
        listed.append(f"{name}: {terms[1].strip()}")
        for file, held in notices:
            by_text.setdefault(whole(held), []).append(f"{name}/{file}")
    summary = plain("<h2>" + own[1])
    summary += f"\nCrates the standard library is built with for {TARGET}:\n\n"
    summary += "".join(f"{line}\n" for line in sorted(listed))
    found = [(OWN, summary)]
    named = {
        word for expression in TERMS.findall(own[1]) for word in IDENTIFIER.findall(expression)
    }
    for identifier in sorted(named - set(WORDS)):
        license_text = root / "share/doc/rust/licenses" / f"{identifier}.txt"
        if not license_text.is_file():
            raise ValueError(f"{license_text} is missing")
        found.append(
            (f"licenses/{identifier}.txt", whole(license_text.read_text(encoding="utf-8")))
        )
    return found + [(", ".join(names), held) for held, names in by_text.items()]


def installed(repo: Path) -> Path:
    """The folder of the pinned toolchain on this computer. Nothing is installed to find it."""
    rustc = shutil.which("rustc")
    if not rustc:
        raise ValueError("the rustc command is not on PATH")
    lines = []
    for option in ("--version", "--print=sysroot"):
        run = subprocess.run(
            [rustc, option],
            cwd=repo / CRATE,
            env={**os.environ, "RUSTUP_AUTO_INSTALL": "0"},
            capture_output=True,
            text=True,
            timeout=60,
        )
        if run.returncode != 0:
            raise ValueError(f"rustc {option} failed: {run.stderr.strip()}")
        lines.append(run.stdout.strip())
    version = lines[0].split()[1] if len(lines[0].split()) > 1 else "nothing"
    if version != pinned(repo):
        raise ValueError(f"rustc is {version}, and {CRATE} pins {pinned(repo)}")
    return Path(lines[1])
