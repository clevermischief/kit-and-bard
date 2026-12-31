"""Offline checks of the license texts the app serves, with synthetic modules and packages."""

import hashlib
import io
import json
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import dependency_notices as notices

ROOT = notices.ROOT
# SHA-256 of the Apache License 2.0 text as the Apache Software Foundation publishes it at
# https://www.apache.org/licenses/LICENSE-2.0.txt.
APACHE_2_0 = "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30"
IMAGE = "registry.example/node@sha256:" + "a" * 64
ALPHA = f"{notices.GO_MODULE}: example.org/alpha v1.2.3"
LEFT = f"{notices.NPM}: left 1.0.0"


def terms(holder: str) -> str:
    return f"Copyright (c) {holder}\n\n" + "Permission is granted to use this software.\n" * 12


def put(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(text.encode())


def change(path: Path, old: str, new: str) -> None:
    text = path.read_bytes().decode()
    if old not in text:
        raise AssertionError(f"{old!r} is not in {path}")
    path.write_bytes(text.replace(old, new).encode())


class Fixture(unittest.TestCase):
    """A small tree: two Go modules, one runtime package and one build package."""

    packages = ("left", "builder")

    def setUp(self) -> None:
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.repo, self.go, self.cache = root / "repo", root / "go", root / "mod"
        self.modules = root / "node_modules"
        put(
            self.repo / "go.mod",
            "module example\n\ngo 1.30.1\n\nrequire (\n\texample.org/alpha v1.2.3\n"
            "\texample.org/beta v0.4.0 // indirect\n)\n",
        )
        put(self.go / "VERSION", "go1.30.1\n")
        put(self.go / "LICENSE", terms("The Go Authors"))
        put(self.cache / "example.org/alpha@v1.2.3/LICENSE", terms("Alpha authors"))
        put(self.cache / "example.org/beta@v0.4.0/COPYING", terms("Beta authors"))
        put(self.repo / "web/package.json", json.dumps({"dependencies": {"left": "1.0.0"}}))
        lock = {
            "node_modules/left": {"version": "1.0.0"},
            "node_modules/builder": {"version": "2.0.0"},
        }
        put(self.repo / "web/package-lock.json", json.dumps({"packages": lock}))
        for name, version in (("left", "1.0.0"), ("builder", "2.0.0")):
            put(self.modules / name / "package.json", json.dumps({"version": version}))
            put(self.modules / name / "LICENSE", terms(f"{name} authors"))
        put(self.repo / "legal/licenses/SecLists-MIT.txt", terms("List authors"))
        put(self.repo / "legal/licenses/Apache-2.0.txt", terms("Table authors"))
        put(
            self.repo / notices.INVENTORY,
            "| `example.org/alpha` | `v1.2.3` |\n| `example.org/beta` | `v0.4.0` |\n"
            "| `left` | `1.0.0` |\n| `builder` | `2.0.0` |\n",
        )
        put(self.repo / "scripts/npm.sh", f'#!/bin/sh\nIMAGE="{IMAGE}"\n')

    def write(self) -> None:
        notices.write_server(self.repo, self.go, self.cache)
        notices.write_web(self.repo, self.modules, self.packages)

    def problems(self) -> list[str]:
        return notices.problems(self.repo, self.packages)

    def held(self, name: str) -> dict[str, dict[str, str]]:
        return notices.sections(notices.read(self.repo / name))


class PinTests(Fixture):
    def setUp(self) -> None:
        super().setUp()
        self.write()

    def test_every_pinned_part_has_its_whole_text(self) -> None:
        self.assertEqual(
            set(self.held(notices.SERVER)),
            {
                f"{notices.GO_RELEASE}: go1.30.1",
                ALPHA,
                f"{notices.GO_MODULE}: example.org/beta v0.4.0",
                notices.PASSWORDS,
            },
        )
        self.assertEqual(self.held(notices.SERVER)[ALPHA], {"LICENSE": terms("Alpha authors")})
        self.assertEqual(
            set(self.held(notices.WEB)), {LEFT, f"{notices.NPM}: builder 2.0.0", notices.PATTERNS}
        )
        self.assertEqual(self.held(notices.WEB)[LEFT], {"LICENSE": terms("left authors")})
        self.assertEqual(self.problems(), [])

    def test_module_added_to_go_mod_needs_its_text(self) -> None:
        change(self.repo / "go.mod", ")", "\texample.org/gamma v0.1.0\n)")
        change(
            self.repo / notices.INVENTORY,
            "| `left`",
            "| `example.org/gamma` | `v0.1.0` |\n| `left`",
        )
        self.assertEqual(
            self.problems(),
            [
                f"{notices.SERVER} has no license text for {notices.GO_MODULE}: example.org/gamma v0.1.0"
            ],
        )

    def test_changed_module_version_needs_a_new_text(self) -> None:
        change(self.repo / "go.mod", "alpha v1.2.3", "alpha v1.2.4")
        change(self.repo / notices.INVENTORY, "`v1.2.3`", "`v1.2.4`")
        self.assertEqual(
            self.problems(),
            [
                f"{notices.SERVER} has no license text for {notices.GO_MODULE}: example.org/alpha v1.2.4",
                f"{notices.SERVER} holds a text for {ALPHA}, which is not pinned",
            ],
        )

    def test_removed_module_leaves_no_text_behind(self) -> None:
        change(self.repo / "go.mod", "\texample.org/beta v0.4.0 // indirect\n", "")
        self.assertEqual(
            self.problems(),
            [
                f"{notices.SERVER} holds a text for {notices.GO_MODULE}: example.org/beta v0.4.0, "
                "which is not pinned"
            ],
        )

    def test_another_go_release_needs_its_text(self) -> None:
        change(self.repo / "go.mod", "go 1.30.1", "go 1.30.2")
        self.assertIn(
            f"{notices.SERVER} has no license text for {notices.GO_RELEASE}: go1.30.2",
            self.problems(),
        )

    def test_new_runtime_package_must_be_listed(self) -> None:
        put(
            self.repo / "web/package.json",
            json.dumps({"dependencies": {"left": "1", "right": "1"}}),
        )
        self.assertEqual(
            self.problems(), ["web/package.json depends on right, which NPM_PACKAGES does not list"]
        )

    def test_changed_package_version_needs_a_new_text(self) -> None:
        change(self.repo / "web/package-lock.json", '"version": "1.0.0"', '"version": "1.0.1"')
        change(self.repo / notices.INVENTORY, "`1.0.0`", "`1.0.1`")
        self.assertEqual(
            self.problems(),
            [
                f"{notices.WEB} has no license text for {notices.NPM}: left 1.0.1",
                f"{notices.WEB} holds a text for {LEFT}, which is not pinned",
            ],
        )

    def test_listed_package_must_be_in_the_lockfile(self) -> None:
        found = notices.problems(self.repo, (*self.packages, "ghost"))
        self.assertEqual(found, ["web/package-lock.json does not hold ghost"])

    def test_text_cut_short_is_reported(self) -> None:
        change(self.repo / notices.SERVER, terms("Alpha authors"), "Copyright (c) Alpha authors\n")
        self.assertEqual(
            self.problems(), [f"{notices.SERVER}: the text for {ALPHA} is missing or cut short"]
        )

    def test_missing_file_is_reported(self) -> None:
        (self.repo / notices.WEB).unlink()
        self.assertEqual(self.problems(), [f"{notices.WEB} is missing"])

    def test_inventory_must_name_every_pinned_version(self) -> None:
        change(self.repo / notices.INVENTORY, "| `builder` | `2.0.0` |", "| `builder` | `1.9.0` |")
        self.assertEqual(
            self.problems(), [f"{notices.INVENTORY} does not list `builder` at `2.0.0`"]
        )

    def test_served_copy_must_equal_the_tracked_license(self) -> None:
        put(self.repo / "legal/licenses/SecLists-MIT.txt", terms("Somebody else"))
        self.assertEqual(
            self.problems(),
            [
                f"{notices.SERVER}: the text for {notices.PASSWORDS} differs from "
                "legal/licenses/SecLists-MIT.txt"
            ],
        )


class SourceTests(Fixture):
    def test_module_without_a_license_file_is_refused(self) -> None:
        (self.cache / "example.org/beta@v0.4.0/COPYING").rename(
            self.cache / "example.org/beta@v0.4.0/README.md"
        )
        with self.assertRaisesRegex(ValueError, "no license file in .*beta@v0.4.0"):
            self.write()
        self.assertFalse((self.repo / notices.SERVER).exists())

    def test_module_missing_from_the_cache_is_refused(self) -> None:
        shutil.rmtree(self.cache / "example.org/alpha@v1.2.3")
        with self.assertRaisesRegex(ValueError, "alpha v1.2.3 is not in the Go module cache"):
            self.write()

    def test_another_go_release_on_this_computer_is_refused(self) -> None:
        put(self.go / "VERSION", "go1.29.9\n")
        with self.assertRaisesRegex(ValueError, "holds go1.29.9, and go.mod names go1.30.1"):
            self.write()

    def test_another_installed_package_version_is_refused(self) -> None:
        put(self.modules / "left/package.json", json.dumps({"version": "0.9.0"}))
        with self.assertRaisesRegex(ValueError, "holds 0.9.0, and the lockfile pins 1.0.0"):
            self.write()

    def test_nested_files_count_and_test_data_and_code_do_not(self) -> None:
        module = self.cache / "example.org/alpha@v1.2.3"
        put(module / "lib/LICENSE.codec", terms("Codec authors"))
        put(module / "testdata/COPYING", terms("Test data authors"))
        put(module / ".github/LICENSE", terms("Hidden authors"))
        put(module / "license.go", "package alpha\n")
        put(self.modules / "left/dist/LICENSE", terms("Nested package authors"))
        self.write()
        self.assertEqual(set(self.held(notices.SERVER)[ALPHA]), {"LICENSE", "lib/LICENSE.codec"})
        self.assertEqual(set(self.held(notices.WEB)[LEFT]), {"LICENSE"})

    def test_same_text_under_two_names_is_written_once(self) -> None:
        put(self.cache / "example.org/alpha@v1.2.3/NOTICE", terms("Alpha authors"))
        self.write()
        self.assertEqual(
            self.held(notices.SERVER)[ALPHA], {"LICENSE, NOTICE": terms("Alpha authors")}
        )

    def test_only_line_endings_change(self) -> None:
        kept = "\n  Leading blank line, trailing spaces   \n\tand a tab\n\n" + terms(
            "Alpha authors"
        )
        raw = "\ufeff" + kept.replace("\n", "\r\n")
        (self.cache / "example.org/alpha@v1.2.3/LICENSE").write_bytes(raw.encode())
        self.write()
        self.assertEqual(self.held(notices.SERVER)[ALPHA], {"LICENSE": kept})
        self.assertNotIn(b"\r", (self.repo / notices.SERVER).read_bytes())

    def test_text_holding_a_separator_line_is_refused(self) -> None:
        for line in (notices.BAR, "---- file: LICENSE ----"):
            put(self.cache / "example.org/alpha@v1.2.3/LICENSE", terms("Alpha") + line + "\n")
            with self.subTest(line=line), self.assertRaisesRegex(ValueError, "separator"):
                self.write()

    def test_capital_letters_follow_the_module_cache_rule(self) -> None:
        # The Go Modules Reference gives this folder for this module path.
        self.assertEqual(
            notices.cache_folder("github.com/Azure/azure-sdk-for-go", "v1.0.0"),
            "github.com/!azure/azure-sdk-for-go@v1.0.0",
        )

    def test_go_mod_forms(self) -> None:
        one_line = "module example\ngo 1.30.1\nrequire example.org/alpha v1.2.3 // indirect\n"
        self.assertEqual(
            notices.go_requirements(one_line), ("1.30.1", [("example.org/alpha", "v1.2.3")])
        )
        for line in ("replace example.org/alpha => ../alpha", "exclude example.org/alpha v1.2.3"):
            with self.subTest(line=line), self.assertRaisesRegex(ValueError, "not supported"):
                notices.go_requirements(one_line + line + "\n")
        with self.assertRaises(ValueError):
            notices.go_requirements("module example\ngo 1.30.1\n")

    def test_volume_copy_runs_offline_from_the_pinned_image(self) -> None:
        packed = io.BytesIO()
        with tarfile.open(fileobj=packed, mode="w") as archive:
            for name in ("left/package.json", "left/LICENSE"):
                data = (self.modules / name).read_bytes()
                entry = tarfile.TarInfo(name)
                entry.size = len(data)
                archive.addfile(entry, io.BytesIO(data))
        reply = subprocess.CompletedProcess([], 0, packed.getvalue(), b"")
        target = self.repo / "copied"
        with (
            patch.object(notices.shutil, "which", return_value="docker"),
            patch.object(notices.subprocess, "run", return_value=reply) as run,
        ):
            notices.copy_from_volume(self.repo, ("left",), target)
            command = run.call_args.args[0]
            with self.assertRaisesRegex(ValueError, "does not allow"):
                notices.copy_from_volume(self.repo, ("left; curl example.org",), target)
            put(self.repo / "scripts/npm.sh", 'IMAGE="registry.example/node:24"\n')
            with self.assertRaisesRegex(ValueError, "pinned image is missing"):
                notices.copy_from_volume(self.repo, ("left",), target)
        self.assertEqual(
            command[:7], ["docker", "run", "--rm", "--pull", "never", "--network", "none"]
        )
        self.assertIn("kitandbard-node-modules:/modules:ro", command)
        self.assertIn(IMAGE, command)
        self.assertEqual((target / "left/LICENSE").read_bytes().decode(), terms("left authors"))


class TrackedTreeTests(unittest.TestCase):
    def test_tracked_texts_agree_with_the_pinned_versions(self) -> None:
        self.assertEqual(notices.problems(), [])

    def test_a_tracked_text_has_the_digest_its_publisher_gives(self) -> None:
        held = notices.sections(notices.read(ROOT / notices.WEB))[notices.PATTERNS]
        text = held["legal/licenses/Apache-2.0.txt"]
        self.assertEqual(hashlib.sha256(text.encode()).hexdigest(), APACHE_2_0)

    def test_password_list_credit_is_in_the_served_text(self) -> None:
        credit = "Copyright (c) 2018 Daniel Miessler"
        header = notices.read(ROOT / "internal/backup/common-passwords.txt")[:1000]
        self.assertIn(f"MIT License, {credit}.", header)
        held = notices.sections(notices.read(ROOT / notices.SERVER))[notices.PASSWORDS]
        self.assertIn(credit, held["legal/licenses/SecLists-MIT.txt"])

    def test_settings_and_the_build_use_the_same_names(self) -> None:
        about = notices.read(ROOT / "web/src/lib/components/AboutCard.svelte")
        for name in (notices.SERVER, notices.WEB):
            self.assertIn(f'href="/{name.removeprefix("web/public/")}"', about)
        build = notices.read(ROOT / "web/vite.config.ts")
        self.assertIn(f'"./{notices.WEB.removeprefix("web/")}"', build)
        self.assertIn(f"/^{notices.NPM}: (\\S+) /gm", build)


if __name__ == "__main__":
    unittest.main()
