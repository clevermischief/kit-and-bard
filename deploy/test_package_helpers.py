"""Offline checks of the helper inputs, source archive and package, with synthetic files."""

from email.message import Message
import hashlib
import io
import os
from pathlib import Path
import re
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import urllib.error
import zipfile

import fetch_7zip
import package_helpers as helpers

ROOT = helpers.HERE.parent
SHARE = "ffmpeg-runtime/usr/local/share/"
# ELF64 little-endian headers. The ELF specification gives machine 62 to x86-64 and 183 to
# AArch64.
X86_64 = b"\x7fELF\x02\x01" + bytes(12) + bytes([62, 0])
AARCH64 = b"\x7fELF\x02\x01" + bytes(12) + bytes([183, 0])
SOURCE_LINE = b"0" * 64 + b"  helper-sources.zip\n"


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def pin(name: str, data: bytes) -> helpers.Pin:
    return (sha256(data), f"https://downloads.example/pool/{name}", name)


class Reply(io.BytesIO):
    """What urlopen answers: a body and the address it finally came from."""

    def __init__(self, data: bytes, url: str) -> None:
        super().__init__(data)
        self.url = url


class TempDirTests(unittest.TestCase):
    def setUp(self) -> None:
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)


class PinTests(TempDirTests):
    def test_7zip_pins_agree_with_the_separately_reviewed_fetcher(self) -> None:
        pinned = {
            name: digest for digest, _, name in helpers.pins(helpers.RECIPE / "inputs.sha256")
        }
        for archive, digest in fetch_7zip.BUILDS.values():
            self.assertEqual(pinned[archive], digest)
        self.assertEqual(len(pinned), 13)

    def test_malformed_or_repeated_lines_are_refused(self) -> None:
        good = "a" * 64 + "  https://downloads.example/pool/one.tar.xz"
        listing = self.root / "inputs.sha256"
        listing.write_text(good + "\n", encoding="utf-8")
        self.assertEqual(helpers.pins(listing)[0][2], "one.tar.xz")
        # Debian writes a stable update of a native package with a tilde.
        listing.write_text(good.replace("one", "one_1~deb12u2") + "\n", encoding="utf-8")
        self.assertEqual(helpers.pins(listing)[0][2], "one_1~deb12u2.tar.xz")
        for bad in (
            good.replace("https://", "http://"),
            good.replace("a" * 64, "a" * 63),
            good.replace("a" * 64, "A" * 64),
            good.replace("  ", " "),
            good + "\n" + good,
            "",
        ):
            listing.write_text(bad + "\n", encoding="utf-8")
            with self.assertRaises(ValueError, msg=bad):
                helpers.pins(listing)


class FetchTests(TempDirTests):
    def fetch(self, pinned: list[helpers.Pin], body: bytes, url: str = "") -> None:
        reply = Reply(body, url or pinned[0][1])
        with patch.object(helpers.urllib.request, "urlopen", return_value=reply) as opened:
            try:
                helpers.inputs(self.root, pinned, fetch=True)
            finally:
                self.calls = opened.call_count

    def test_a_download_that_matches_its_pin_is_kept_and_not_fetched_again(self) -> None:
        pinned = [pin("one.tar.xz", b"upstream release")]
        self.fetch(pinned, b"upstream release")
        self.assertEqual((self.root / "one.tar.xz").read_bytes(), b"upstream release")
        self.fetch(pinned, b"never read")
        self.assertEqual(self.calls, 0)

    def test_a_changed_download_is_refused_and_nothing_is_kept(self) -> None:
        with self.assertRaisesRegex(ValueError, "one.tar.xz: download SHA-256 mismatch"):
            self.fetch([pin("one.tar.xz", b"upstream release")], b"upstream release, changed")
        self.assertEqual(list(self.root.iterdir()), [])

    def test_a_redirect_away_from_https_is_refused(self) -> None:
        with self.assertRaisesRegex(ValueError, "redirected away from HTTPS"):
            self.fetch(
                [pin("one.tar.xz", b"upstream release")],
                b"upstream release",
                "http://mirror.example/one.tar.xz",
            )
        self.assertEqual(list(self.root.iterdir()), [])

    def test_a_failed_download_names_the_input_and_keeps_nothing(self) -> None:
        gone = urllib.error.HTTPError(
            "https://downloads.example", 404, "Not Found", Message(), None
        )
        with patch.object(helpers.urllib.request, "urlopen", side_effect=gone):
            with self.assertRaisesRegex(ValueError, "one.tar.xz: download failed: .*404"):
                helpers.inputs(self.root, [pin("one.tar.xz", b"upstream release")], fetch=True)
        self.assertEqual(list(self.root.iterdir()), [])

    def test_a_changed_or_missing_cached_input_is_refused(self) -> None:
        pinned = [pin("one.tar.xz", b"upstream release")]
        with self.assertRaisesRegex(ValueError, "one.tar.xz: missing from"):
            helpers.inputs(self.root, pinned)
        (self.root / "one.tar.xz").write_bytes(b"upstream release, changed")
        with self.assertRaisesRegex(ValueError, "one.tar.xz: cached SHA-256 mismatch"):
            helpers.inputs(self.root, pinned)
        # Fetching never replaces or accepts a file that is already there.
        with self.assertRaisesRegex(ValueError, "one.tar.xz: cached SHA-256 mismatch"):
            self.fetch(pinned, b"upstream release")
        self.assertEqual(self.calls, 0)


class SourceArchiveTests(TempDirTests):
    FILES = {
        "ffmpeg-9.9.tar.xz": b"ffmpeg source",
        "7z9999-src.tar.xz": b"7-zip source",
        "7z9999-linux-x64.tar.xz": b"7-zip programs",
        "7z9999-linux-arm64.tar.xz": b"more 7-zip programs",
    }

    def cache(self, name: str = "cache") -> tuple[Path, list[helpers.Pin]]:
        cache = self.root / name
        cache.mkdir()
        for file, data in self.FILES.items():
            (cache / file).write_bytes(data)
        (cache / "unlisted.txt").write_bytes(b"not an input")
        return cache, [pin(file, data) for file, data in self.FILES.items()]

    def test_archive_holds_the_recipe_and_sources_without_linux_programs(self) -> None:
        cache, pinned = self.cache()
        helpers.write_sources(cache, self.root / "out", pinned)
        with zipfile.ZipFile(self.root / "out" / "helper-sources.zip") as archive:
            self.assertEqual(
                archive.namelist(),
                [
                    "LICENSE",
                    "deploy/Dockerfile.release",
                    "deploy/package_helpers.py",
                    "deploy/helpers/NOTICE.md",
                    "deploy/helpers/README.md",
                    "deploy/helpers/inputs.sha256",
                    "deploy/helpers/build.sh",
                    "deploy/helpers/runtime.sh",
                    "deploy/helpers/inputs/ffmpeg-9.9.tar.xz",
                    "deploy/helpers/inputs/7z9999-src.tar.xz",
                ],
            )
            self.assertEqual(
                archive.read("deploy/helpers/inputs/ffmpeg-9.9.tar.xz"), b"ffmpeg source"
            )
            self.assertEqual(
                archive.read("deploy/helpers/build.sh"),
                (helpers.RECIPE / "build.sh").read_bytes(),
            )

    def test_archive_digest_matches_its_line_and_ignores_file_dates(self) -> None:
        cache, pinned = self.cache()
        line = helpers.write_sources(cache, self.root / "out", pinned)
        first = (self.root / "out" / "helper-sources.zip").read_bytes()
        self.assertEqual(line, f"{sha256(first)}  helper-sources.zip\n")
        self.assertEqual((self.root / "out" / "sources.sha256").read_bytes(), line.encode())
        again, _ = self.cache("later")
        for path in again.iterdir():
            os.utime(path, (86400 * 20000, 86400 * 20000))
        helpers.write_sources(again, self.root / "second", pinned)
        self.assertEqual((self.root / "second" / "helper-sources.zip").read_bytes(), first)
        with zipfile.ZipFile(self.root / "out" / "helper-sources.zip") as archive:
            for info in archive.infolist():
                self.assertEqual(info.date_time, (1980, 1, 1, 0, 0, 0))
                self.assertEqual((info.create_system, info.external_attr), (3, 0o644 << 16))

    def test_a_missing_or_changed_input_stops_before_any_archive_is_written(self) -> None:
        cache, pinned = self.cache()
        (cache / "7z9999-src.tar.xz").unlink()
        with self.assertRaisesRegex(ValueError, "7z9999-src.tar.xz: missing from"):
            helpers.write_sources(cache, self.root / "out", pinned)
        (cache / "7z9999-src.tar.xz").write_bytes(b"7-zip source, changed")
        with self.assertRaisesRegex(ValueError, "7z9999-src.tar.xz: cached SHA-256 mismatch"):
            helpers.write_sources(cache, self.root / "out", pinned)
        self.assertFalse((self.root / "out").exists())

    def test_an_existing_archive_is_never_overwritten(self) -> None:
        cache, pinned = self.cache()
        helpers.write_sources(cache, self.root / "out", pinned)
        with self.assertRaises(FileExistsError):
            helpers.write_sources(cache, self.root / "out", pinned)

    def test_command_line_refuses_a_cache_that_differs_from_the_real_pins(self) -> None:
        cache = self.root / "cache"
        cache.mkdir()
        for _, _, name in helpers.pins(helpers.RECIPE / "inputs.sha256"):
            (cache / name).write_bytes(b"not the pinned release")
        argv = ["package_helpers.py", "sources", str(cache), str(self.root / "out")]
        with patch.object(sys, "argv", argv):
            with self.assertRaisesRegex(SystemExit, "ffmpeg-8.1.4.tar.xz: cached SHA-256 mismatch"):
                helpers.main()
        self.assertFalse((self.root / "out").exists())


class VerifyTests(TempDirTests):
    def package(
        self, *, arm: bool = False, change: dict[str, bytes | int | None] | None = None
    ) -> Path:
        """A package as runtime.sh writes it. A change replaces, re-modes or drops one file."""
        header = AARCH64 if arm else X86_64
        loader = "lib/ld-linux-aarch64.so.1" if arm else "lib64/ld-linux-x86-64.so.2"
        programs = {"7zz": header, "ffmpeg": header, "ffmpeg-runtime/" + loader: header}
        files = {
            **programs,
            "ffmpeg-runtime/lib/libmp3lame.so.0": header,
            "7zip-License.txt": b"7-Zip terms",
            "ffmpeg-LICENSE.txt": b"FFmpeg terms",
            SHARE + "7zip/unRarLicense.txt": b"unRAR terms",
            SHARE + "ffmpeg/config.h": b"configuration",
            SHARE + "helpers/NOTICE.md": b"notice",
            SHARE + "helpers/glibc-copyright": b"glibc",
            SHARE + "helpers/GCC-copyright": b"GCC",
            SHARE + "helpers/ca-certificates-copyright": b"certificates",
            SHARE + "helpers/LAME-COPYING": b"LAME",
            SHARE + "helpers/sources.sha256": SOURCE_LINE,
        }
        if arm:
            files["ffmpeg-runtime/lib/aarch64-linux-gnu/libdl.so.2"] = header
        path = self.root / "helpers.tar.gz"
        with tarfile.open(path, "w:gz") as archive:
            for name, data in files.items():
                member = tarfile.TarInfo("./" + name)
                member.mode = 0o555 if name in programs else 0o444
                wanted = (change or {}).get(name, data)
                if wanted is None:
                    continue
                if isinstance(wanted, int):
                    member.mode = wanted
                else:
                    data = wanted
                member.size = len(data)
                archive.addfile(member, io.BytesIO(data))
        return path

    def test_a_package_for_the_other_architecture_or_other_sources_is_refused(self) -> None:
        package = self.package()
        helpers.verify(package, "amd64", SOURCE_LINE)
        with self.assertRaisesRegex(ValueError, "must be Linux arm64"):
            helpers.verify(package, "arm64", SOURCE_LINE)
        with self.assertRaisesRegex(ValueError, "Mismatched source archive"):
            helpers.verify(package, "amd64", b"1" * 64 + b"  helper-sources.zip\n")
        mixed = self.package(change={"ffmpeg-runtime/lib/libmp3lame.so.0": AARCH64})
        with self.assertRaisesRegex(ValueError, "libmp3lame.so.0 must be Linux amd64"):
            helpers.verify(mixed, "amd64", SOURCE_LINE)

    def test_arm64_needs_libdl_for_7zz(self) -> None:
        helpers.verify(self.package(arm=True), "arm64", SOURCE_LINE)
        missing = self.package(
            arm=True, change={"ffmpeg-runtime/lib/aarch64-linux-gnu/libdl.so.2": None}
        )
        with self.assertRaisesRegex(ValueError, "Missing helper materials.*libdl"):
            helpers.verify(missing, "arm64", SOURCE_LINE)

    def test_a_package_without_a_licence_text_or_source_digest_is_refused(self) -> None:
        for name in (
            "7zip-License.txt",
            "helpers/LAME-COPYING",
            "helpers/ca-certificates-copyright",
            "helpers/sources.sha256",
        ):
            name = name if "/" not in name else SHARE + name
            with self.assertRaisesRegex(ValueError, "Missing helper materials.*" + re.escape(name)):
                helpers.verify(self.package(change={name: None}), "amd64", SOURCE_LINE)

    def test_a_program_that_cannot_be_executed_or_is_empty_is_refused(self) -> None:
        with self.assertRaisesRegex(ValueError, "ffmpeg must be executable"):
            helpers.verify(self.package(change={"ffmpeg": 0o444}), "amd64", SOURCE_LINE)
        with self.assertRaisesRegex(ValueError, "Invalid file 7zip-License.txt"):
            helpers.verify(self.package(change={"7zip-License.txt": b""}), "amd64", SOURCE_LINE)


class RecipeTests(unittest.TestCase):
    """The recipe, the image and the notices must describe the same pinned inputs."""

    def setUp(self) -> None:
        self.pinned = helpers.pins(helpers.RECIPE / "inputs.sha256")
        self.dockerfile = (helpers.HERE / "Dockerfile.release").read_text(encoding="utf-8")

    def stage(self, name: str) -> str:
        found = re.search(rf"(?ms)^FROM [^\n]* AS {name}\n(.*?)(?=^FROM )", self.dockerfile)
        assert found is not None, name
        return found[1]

    def test_every_archive_the_scripts_read_is_pinned(self) -> None:
        names = {name for _, _, name in self.pinned}
        read: set[str] = set()
        for script in ("build.sh", "runtime.sh"):
            text = (helpers.RECIPE / script).read_text(encoding="utf-8")
            for name in re.findall(r'\$inputs/([^\s"]+)', text):
                read.update(name.replace("$arch", arch) for arch in ("x64", "arm64"))
        self.assertGreaterEqual(len(read), 5)
        self.assertLessEqual(read, names)

    def test_the_image_compiles_offline_in_its_one_pinned_builder(self) -> None:
        builders = set(re.findall(r"^FROM \S+ (golang:\S+)", self.dockerfile, re.M))
        self.assertEqual(len(builders), 1)
        self.assertRegex(next(iter(builders)), r"@sha256:[0-9a-f]{64}$")
        online = [
            run
            for stage in ("helper-inputs", "helpers")
            for run in re.findall(r"(?m)^RUN (.*)$", self.stage(stage))
            if not run.startswith("--network=none")
        ]
        self.assertEqual(online, ["python3 deploy/package_helpers.py fetch deploy/helpers/inputs"])
        compile_step = self.stage("helpers")
        for call in ("helpers/build.sh", "helpers/runtime.sh", "package_helpers.py verify"):
            self.assertIn(call, compile_step)

    def test_the_notices_name_the_pinned_versions(self) -> None:
        addresses = "\n".join(url for _, url, _ in self.pinned)
        image_notice = (helpers.RECIPE / "NOTICE.md").read_text(encoding="utf-8")
        inventory = (ROOT / "THIRD_PARTY_NOTICES.md").read_text(encoding="utf-8")
        runtime = (helpers.RECIPE / "runtime.sh").read_text(encoding="utf-8")
        for pinned, shown in (
            ("ffmpeg-8.1.4.", "FFmpeg 8.1.4"),
            ("lame_3.100.", "LAME 3.100"),
            ("/7z2605-src.", "7-Zip 26.05"),
        ):
            self.assertIn(pinned, addresses)
            self.assertIn(shown, image_notice)
            self.assertIn(shown, inventory)
        for version in ("2.36-9+deb12u14", "12.2.0-14+deb12u1", "20250419~deb12u2"):
            self.assertIn(version + ".dsc", addresses)
            self.assertIn(f"'{version}'", runtime)
            self.assertIn(version, inventory)


if __name__ == "__main__":
    unittest.main()
