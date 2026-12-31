"""Offline checks of the release downloads, with a fixture repository and disposable keys."""

import gzip
import io
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import unittest

import downloads
import rehearsal

WORKFLOW = downloads.ROOT / ".github" / "workflows" / "release.yml"
# FIPS 180-4 gives this SHA-256 for the three bytes "abc".
ABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"


class Fixture(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.repo = self.root / "repo"
        self.repo.mkdir()

    def git(self, *args):
        identity = ["-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid"]
        command = ["git", *identity, "-c", "commit.gpgSign=false", *args]
        return subprocess.check_output(command, cwd=self.repo).decode().strip()

    def commit(self, files):
        if not (self.repo / ".git").exists():
            self.git("init", "-q")
        for name, data in files.items():
            (self.repo / name).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / name).write_bytes(data)
        self.git("add", "--all")
        self.git("commit", "-qm", "Fixture")
        return self.git("rev-parse", "HEAD")

    def public_tree(self, version="0.1.0"):
        return self.commit(
            {
                ".gitattributes": b"* text=auto eol=lf\n",
                "CHANGELOG.md": f"# Changelog\n\n## [{version}] - Fixture\n".encode(),
                "deploy/run.sh": b"#!/bin/sh\n",
                "README.md": b"fixture\n",
            }
        )


class CandidateTests(Fixture):
    def test_requires_the_exact_clean_public_commit_and_version(self):
        revision = self.public_tree()
        downloads.candidate(self.repo, "0.1.0", revision)
        for version, commit, message in (
            ("v0.1.0", revision, "semantic version"),
            ("0.1", revision, "semantic version"),
            ("0.1.0", revision[:12], "full public commit"),
            ("0.1.0", "1" * 40, "full public commit"),
            ("0.1.1", revision, "changelog heading"),
        ):
            with self.subTest(version=version), self.assertRaisesRegex(ValueError, message):
                downloads.candidate(self.repo, version, commit)
        (self.repo / "untracked").write_bytes(b"left over")
        with self.assertRaisesRegex(ValueError, "clean checkout"):
            downloads.candidate(self.repo, "0.1.0", revision)

    def test_refuses_a_changed_file_and_the_development_tree(self):
        revision = self.public_tree()
        (self.repo / "README.md").write_bytes(b"edited\n")
        with self.assertRaisesRegex(ValueError, "clean checkout"):
            downloads.candidate(self.repo, "0.1.0", revision)
        revision = self.commit({"tools/release_tree.py": b"# export tool\n"})
        with self.assertRaisesRegex(ValueError, "clean checkout"):
            downloads.candidate(self.repo, "0.1.0", revision)

    def test_a_prerelease_needs_its_own_changelog_heading(self):
        revision = self.public_tree("0.1.0-rc.1")
        downloads.candidate(self.repo, "0.1.0-rc.1", revision)
        with self.assertRaisesRegex(ValueError, "changelog heading"):
            downloads.candidate(self.repo, "0.1.0", revision)


class SourceTests(Fixture):
    def repack(self, data, change):
        """Rebuild a source archive with one change, keeping the commit it names."""
        buffer = io.BytesIO()
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as source:
            members = [(entry, source.extractfile(entry)) for entry in source]
            headers = dict(source.pax_headers)
            with gzip.GzipFile(fileobj=buffer, mode="wb", mtime=0) as packed:
                with tarfile.open(
                    fileobj=packed, mode="w", format=tarfile.PAX_FORMAT, pax_headers=headers
                ) as target:
                    for entry, stream in members:
                        content = stream.read() if stream else None
                        entry, content = change(entry, content)
                        if entry is not None:
                            entry.size = len(content) if content is not None else 0
                            target.addfile(entry, io.BytesIO(content) if content else None)
        return buffer.getvalue()

    def test_the_archive_is_the_commit_and_nothing_else(self):
        revision = self.public_tree()
        data = downloads.source_archive(self.repo, "0.1.0", revision)
        downloads.check_source(self.repo, data, "0.1.0", revision)
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
            names = sorted(entry.name for entry in archive if entry.isfile())
            self.assertEqual(archive.pax_headers["comment"], revision)
        prefix = "kit-and-bard-0.1.0/"
        files = [".gitattributes", "CHANGELOG.md", "README.md", "deploy/run.sh"]
        self.assertEqual(names, [prefix + name for name in files])
        self.assertEqual(downloads.source_name("0.1.0"), "kit-and-bard-0.1.0-src.tar.gz")
        with self.assertRaisesRegex(ValueError, "Missing or unexpected"):
            downloads.check_source(self.repo, data, "0.1.1", revision)

    def test_a_changed_added_or_missing_file_is_refused(self):
        revision = self.public_tree()
        data = downloads.source_archive(self.repo, "0.1.0", revision)
        readme = "kit-and-bard-0.1.0/README.md"

        def edited(entry, content):
            return entry, b"edited\n" if entry.name == readme else content

        def removed(entry, content):
            return (None, None) if entry.name == readme else (entry, content)

        def renamed(entry, content):
            if entry.name == readme:
                entry.name = "kit-and-bard-0.1.0/.env"
            return entry, content

        def runnable(entry, content):
            if entry.name == readme:
                entry.mode = 0o775
            return entry, content

        downloads.check_source(self.repo, self.repack(data, lambda *item: item), "0.1.0", revision)
        for change, message in (
            (edited, "Source mismatch"),
            (removed, "Missing or unexpected"),
            (renamed, "Missing or unexpected"),
            (runnable, "Incorrect mode"),
        ):
            with self.subTest(change=change.__name__), self.assertRaisesRegex(ValueError, message):
                downloads.check_source(self.repo, self.repack(data, change), "0.1.0", revision)

    def test_an_archive_of_another_commit_is_refused(self):
        first = self.public_tree()
        data = downloads.source_archive(self.repo, "0.1.0", first)
        self.git("commit", "-q", "--allow-empty", "-m", "Same files")
        second = self.git("rev-parse", "HEAD")
        self.assertNotEqual(first, second)
        with self.assertRaisesRegex(ValueError, "another commit"):
            downloads.check_source(self.repo, data, "0.1.0", second)
        downloads.check_source(self.repo, data, "0.1.0", first)


class DownloadTests(Fixture):
    def setUp(self):
        super().setUp()
        self.revision = self.public_tree()
        self.package = self.root / "helper-package"
        self.package.mkdir()
        (self.package / "helper-sources.zip").write_bytes(b"synthetic helper sources\n")
        line = downloads.checksum("helper-sources.zip", b"synthetic helper sources\n")
        (self.package / "sources.sha256").write_bytes(line)
        self.out = self.root / "downloads"
        self.key, self.signers = rehearsal.authority(self.root, "release-test")
        self.source = "kit-and-bard-0.1.0-src.tar.gz"

    def prepare(self):
        downloads.prepare(self.repo, "0.1.0", self.revision, self.package, self.out)

    def sign(self, key=None, namespace=downloads.NAMESPACE):
        sums = sorted(self.out.glob("*.sha256"))
        rehearsal.ssh_sign(key or self.key, namespace, *sums)

    def verify(self):
        downloads.verify(self.repo, "0.1.0", self.revision, self.out, self.signers)

    def test_a_checksum_line_names_the_file_and_its_known_digest(self):
        self.assertEqual(downloads.checksum("name.zip", b"abc"), f"{ABC}  name.zip\n".encode())

    def test_prepare_writes_four_unsigned_files_once(self):
        self.prepare()
        names = sorted(path.name for path in self.out.iterdir())
        expected = [self.source, self.source + ".sha256"]
        self.assertEqual(names, ["helper-sources.zip", "helper-sources.zip.sha256", *expected])
        line = (self.out / "helper-sources.zip.sha256").read_bytes()
        self.assertEqual(line, (self.package / "sources.sha256").read_bytes())
        with self.assertRaises(FileExistsError):
            self.prepare()

    def test_prepare_refuses_helper_sources_that_differ_from_their_recorded_digest(self):
        (self.package / "helper-sources.zip").write_bytes(b"another archive\n")
        with self.assertRaisesRegex(ValueError, "differs from the digest"):
            self.prepare()
        self.assertFalse(self.out.exists())

    def test_verifies_the_six_signed_files(self):
        self.prepare()
        self.sign()
        self.verify()
        for name in ("cosign.pub", "release.json", "image.sigstore.json"):
            (self.out / name).write_bytes(b"image verification file")
        self.verify()

    def test_a_missing_signature_or_a_stray_file_is_refused(self):
        self.prepare()
        with self.assertRaisesRegex(ValueError, "Missing or unexpected"):
            self.verify()
        self.sign()
        (self.out / "notes.txt").write_bytes(b"stray")
        with self.assertRaisesRegex(ValueError, "notes.txt"):
            self.verify()

    def test_changed_bytes_are_refused(self):
        self.prepare()
        self.sign()
        for name in ("helper-sources.zip", self.source):
            path = self.out / name
            original = path.read_bytes()
            path.write_bytes(original + b"x")
            with self.subTest(changed=name), self.assertRaisesRegex(ValueError, "checksum"):
                self.verify()
            # A matching checksum does not help: the release key never signed it.
            (self.out / (name + ".sha256")).write_bytes(downloads.checksum(name, original + b"x"))
            with self.subTest(resummed=name), self.assertRaisesRegex(ValueError, "signature"):
                self.verify()
            path.write_bytes(original)
            (self.out / (name + ".sha256")).write_bytes(downloads.checksum(name, original))
        self.verify()

    def test_another_signer_or_another_purpose_is_refused(self):
        stranger, _ = rehearsal.authority(self.root, "stranger-test")
        for options in ({"key": stranger}, {"namespace": "cosign@kitandbard.com"}):
            self.prepare()
            self.sign(**options)
            with self.subTest(options=options), self.assertRaisesRegex(ValueError, "signature"):
                self.verify()
            for path in self.out.iterdir():
                path.unlink()
            self.out.rmdir()

    def test_one_download_cannot_stand_in_for_the_other(self):
        self.prepare()
        self.sign()
        data = (self.out / "helper-sources.zip").read_bytes()
        for suffix in (".sha256", ".sha256.sig"):
            swapped = (self.out / ("helper-sources.zip" + suffix)).read_bytes()
            (self.out / (self.source + suffix)).write_bytes(swapped)
        with self.assertRaisesRegex(ValueError, "filename or checksum"):
            downloads.verify_digest(self.out, self.source, data, self.signers)


class WorkflowTests(unittest.TestCase):
    """The Release workflow only builds and tests. It never signs, pushes or publishes."""

    def setUp(self):
        self.text = WORKFLOW.read_text(encoding="utf-8")

    def test_the_workflow_cannot_publish_or_sign(self):
        forbidden_words = ("secrets.", "packages:", "id-token", "attestations", "contents: write")
        forbidden_words += ("cosign", "docker/login-action", "push: true", "gh release")
        for forbidden in (*forbidden_words, "environment:"):
            with self.subTest(forbidden=forbidden):
                self.assertNotIn(forbidden, self.text)
        self.assertEqual(
            re.findall(r"(?m)^permissions:\n((?:  .+\n)+)", self.text), ["  contents: read\n"]
        )
        self.assertEqual(
            re.findall(r"(?m)^  (\S+):\n    name:", self.text), ["prepare", "verify-images"]
        )
        triggers = self.text.split("\non:\n")[1].split("\npermissions:")[0]
        self.assertEqual(re.findall(r"(?m)^  (\w+):", triggers), ["workflow_dispatch"])

    def test_the_workflow_uses_the_one_source_recipe_and_runs_these_checks(self):
        self.assertIn("python3 -B deploy/release/downloads.py source", self.text)
        self.assertNotIn("git archive", self.text)
        self.assertIn('discover -s deploy/release -p "test_*.py"', self.text)
        self.assertIn("cmp image-sources.sha256 helper-package/sources.sha256", self.text)


if __name__ == "__main__":
    unittest.main()
