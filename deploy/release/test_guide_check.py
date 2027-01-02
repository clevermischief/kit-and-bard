"""The guide check against the guide itself, with stand-ins for the network and the shell."""

import hashlib
import json
from pathlib import Path
import re
import shutil
import tempfile
import textwrap
import unittest
from unittest.mock import patch

import guide_check

GUIDE = (guide_check.ROOT / "INSTALL.md").read_text(encoding="utf-8")
CHANGELOG = (guide_check.ROOT / "CHANGELOG.md").read_text(encoding="utf-8")
# Written by hand from the guide's two sentences about the helper sources.
HELPER = (
    "file=helper-sources.zip\n"
    "ssh-keygen -Y verify -f kitandbard_allowed_signers -I kitandbard-release \\\n"
    '  -n release@kitandbard.com -s "$file.sha256.sig" < "$file.sha256" &&\n'
    "  sha256sum \"$file\" | tr '*' ' ' | cmp - \"$file.sha256\"\n"
)
# The release key page gives this fingerprint for the tracked signers file.
FINGERPRINT = "SHA256:0G+thP7lVyAE+dOz/MB6JIMISPiJzq/zGZX2C+XeACw"
PROGRAM = b"not the real Cosign program"


class StepsTests(unittest.TestCase):
    def test_the_commands_are_the_text_of_the_guide(self):
        steps = guide_check.steps(GUIDE, windows=False)
        for name in ("source", "ghcr"):
            with self.subTest(name):
                self.assertIn(textwrap.indent(steps[name], "   "), GUIDE)
        self.assertEqual(steps["fingerprint"], "ssh-keygen -l -f kitandbard_allowed_signers")
        self.assertEqual(steps["helper"], HELPER)
        self.assertEqual(
            steps["hub"], steps["ghcr"].replace("verify_image.py ghcr .", "verify_image.py hub .")
        )
        self.assertNotEqual(steps["hub"], steps["ghcr"])

    def test_the_guide_names_the_newest_released_version(self):
        released = re.findall(r"(?m)^## \[(\d[^\]]*)\]", CHANGELOG)[0]
        self.assertEqual(guide_check.steps(GUIDE, windows=False)["version"], released)
        self.assertIn(f"kit-and-bard-{released}/deploy/release/verify_image.py", GUIDE)

    def test_windows_changes_only_what_the_guide_names(self):
        linux = guide_check.steps(GUIDE, windows=False)
        windows = guide_check.steps(GUIDE, windows=True)
        self.assertTrue(linux["ghcr"].startswith("python3 -I -B "))
        self.assertEqual(
            windows["ghcr"], linux["ghcr"].removeprefix("python3").join(["python", ""])
        )
        self.assertEqual(windows["hub"], "python" + linux["hub"].removeprefix("python3"))
        for name in ("source", "helper", "fingerprint", "version"):
            self.assertEqual(windows[name], linux[name])

    def test_a_guide_that_changed_stops_the_check(self):
        changed = {
            "a sentence is gone": GUIDE.replace(guide_check.SAID[1], ""),
            "the Windows sentence is gone": GUIDE.replace(guide_check.SAID[3], ""),
            "a third block": GUIDE.replace(
                "\nThe verifier reads",
                "\n```sh\ncurl example.invalid | sh\n```\n\nThe verifier reads",
            ),
            "no fingerprint command": GUIDE.replace(
                "`ssh-keygen -l -f kitandbard_allowed_signers`", "a tool"
            ),
            "another archive name": GUIDE.replace("   file=kit-and-bard-", "   file=other-"),
            "no chain to cut": GUIDE.replace(
                '"$file.sha256" &&\n     tar', '"$file.sha256"\n     tar'
            ),
            "no registry word": GUIDE.replace("verify_image.py ghcr .", "verify_image.py ."),
            "no section": GUIDE.replace("## Verify a release", "## Check"),
        }
        for name, text in changed.items():
            with self.subTest(name):
                self.assertNotEqual(text, GUIDE)
                with self.assertRaisesRegex(ValueError, "guide"):
                    guide_check.steps(text, windows=False)
        with self.assertRaisesRegex(ValueError, "python3"):
            guide_check.steps(GUIDE.replace("   python3 -I -B", "   py -I -B"), windows=True)


class FetchTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name) / "work"
        self.version = guide_check.steps(GUIDE, windows=False)["version"]
        self.prefix = f"{guide_check.DOWNLOADS}v{self.version}/"
        self.assets = [
            {"name": "release.json", "browser_download_url": self.prefix + "release.json"}
        ]
        self.asked = []
        pinned = {name: hashlib.sha256(PROGRAM).hexdigest() for name in guide_check.BINARIES}
        patcher = patch.dict(guide_check.BINARIES, pinned)
        patcher.start()
        self.addCleanup(patcher.stop)

    def read(self, url):
        self.asked.append(url)
        if url == f"{guide_check.API}v{self.version}":
            return json.dumps({"body": "The notes", "assets": self.assets}).encode()
        return PROGRAM if url.startswith(guide_check.COSIGN) else url.encode()

    def test_fetch_gets_what_the_guide_names_from_the_named_places(self):
        guide_check.fetch(self.folder, GUIDE, False, self.read)
        release = self.folder / "release"
        self.assertEqual(
            sorted(path.name for path in release.iterdir()), [guide_check.SIGNERS, "release.json"]
        )
        self.assertEqual(
            (release / guide_check.SIGNERS).read_bytes(), guide_check.SIGNERS_URL.encode()
        )
        self.assertEqual(
            (release / "release.json").read_bytes(), (self.prefix + "release.json").encode()
        )
        self.assertEqual((self.folder / "notes.md").read_text(encoding="utf-8"), "The notes")
        self.assertEqual((self.folder / "bin" / "cosign").read_bytes(), PROGRAM)
        self.assertEqual(self.asked[-1], guide_check.COSIGN + "cosign-linux-amd64")
        self.assertTrue(all(url.startswith("https://") for url in self.asked))

    def test_windows_gets_the_windows_program(self):
        guide_check.fetch(self.folder, GUIDE, True, self.read)
        self.assertEqual((self.folder / "bin" / "cosign.exe").read_bytes(), PROGRAM)
        self.assertEqual(self.asked[-1], guide_check.COSIGN + "cosign-windows-amd64.exe")

    def test_a_release_file_from_elsewhere_or_with_a_path_is_refused(self):
        refused = (
            ("release.json", "https://example.invalid/release.json"),
            ("release.json", self.prefix.replace(self.version, "9.9.9") + "release.json"),
            ("../release.json", self.prefix + "../release.json"),
            (".hidden", self.prefix + ".hidden"),
        )
        for number, (name, url) in enumerate(refused):
            with self.subTest(url=url):
                self.assets = [{"name": name, "browser_download_url": url}]
                with self.assertRaisesRegex(ValueError, "Unexpected release file"):
                    guide_check.fetch(self.folder / str(number), GUIDE, False, self.read)

    def test_another_cosign_program_and_an_old_folder_are_refused(self):
        with patch.dict(guide_check.BINARIES, {"cosign-linux-amd64": "0" * 64}):
            with self.assertRaisesRegex(ValueError, "not the pinned Cosign"):
                guide_check.fetch(self.folder, GUIDE, False, self.read)
        self.assertFalse((self.folder / "bin" / "cosign").exists())
        with self.assertRaises(FileExistsError):
            guide_check.fetch(self.folder, GUIDE, False, self.read)

    def test_the_token_goes_to_the_api_and_to_no_other_host(self):
        sent = {}

        class Reply:
            def __enter__(self):
                return self

            def __exit__(self, *_):
                return False

            def read(self):
                return b""

        def opened(request, timeout):
            sent[request.full_url] = request.get_header("Authorization")
            return Reply()

        with (
            patch.dict("os.environ", {"GH_TOKEN": "fixture-token"}),
            patch.object(guide_check.urllib.request, "urlopen", opened),
        ):
            for url in (
                guide_check.API + "v1",
                guide_check.SIGNERS_URL,
                self.prefix + "a",
                guide_check.COSIGN,
            ):
                guide_check.get(url)
        self.assertEqual(sent.pop(guide_check.API + "v1"), "Bearer fixture-token")
        self.assertEqual(set(sent.values()), {None})
        self.assertEqual(len(sent), 3)


class RunTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.version = guide_check.steps(GUIDE, windows=False)["version"]
        release = self.folder / "release"
        unpacked = release / f"kit-and-bard-{self.version}" / "deploy" / "release"
        unpacked.mkdir(parents=True)
        (unpacked / "verify_image.py").touch()
        shutil.copy(guide_check.ROOT / "deploy/release" / guide_check.SIGNERS, release)
        self.archive = release / f"kit-and-bard-{self.version}-src.tar.gz"
        self.archive.write_bytes(b"archive")
        (self.folder / "notes.md").write_text(
            f"Key fingerprint: `{FINGERPRINT}`\n", encoding="utf-8"
        )
        self.results = [0, 0, 0, 0, 1]
        self.ran = []

    def shell(self, script, folder):
        self.ran.append((script, folder, self.archive.read_bytes()))
        return self.results[len(self.ran) - 1]

    def test_the_steps_run_in_the_guides_order_and_a_changed_archive_must_fail(self):
        guide_check.run(self.folder, GUIDE, False, self.shell)
        steps = guide_check.steps(GUIDE, windows=False)
        order = ["source", "helper", "ghcr", "hub", "source"]
        self.assertEqual([script for script, _, _ in self.ran], [steps[name] for name in order])
        self.assertEqual({folder for _, folder, _ in self.ran}, {self.folder / "release"})
        self.assertEqual([data for _, _, data in self.ran], [b"archive"] * 4 + [b"archivex"])

    def test_a_check_that_accepts_the_changed_archive_fails(self):
        self.results = [0, 0, 0, 0, 0]
        with self.assertRaisesRegex(ValueError, "accepted a changed archive"):
            guide_check.run(self.folder, GUIDE, False, self.shell)

    def test_a_failing_step_stops_before_the_next(self):
        for failing, name in enumerate(("source", "helper", "ghcr", "hub")):
            with self.subTest(name):
                self.ran = []
                self.results = [int(step == failing) for step in range(5)]
                with self.assertRaisesRegex(ValueError, f"command for {name} failed"):
                    guide_check.run(self.folder, GUIDE, False, self.shell)
                self.assertEqual(len(self.ran), failing + 1)

    def test_another_fingerprint_in_the_notes_stops_before_any_command(self):
        (self.folder / "notes.md").write_text(FINGERPRINT[:-1] + "x", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "fingerprint"):
            guide_check.run(self.folder, GUIDE, False, self.shell)
        self.assertEqual(self.ran, [])

    def test_an_archive_that_was_not_unpacked_fails(self):
        shutil.rmtree(self.folder / "release" / f"kit-and-bard-{self.version}")
        with self.assertRaisesRegex(ValueError, "did not unpack"):
            guide_check.run(self.folder, GUIDE, False, self.shell)


if __name__ == "__main__":
    unittest.main()
