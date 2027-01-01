"""Offline checks of the release record, its endorsement and the boundary of test signing."""

import base64
import hashlib
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch

import image_cosign as cosign
import image_layout
import image_signing as signing
import rehearsal
import verify_image

ROOT = Path(__file__).resolve().parents[2]
KEY = b"-----BEGIN PUBLIC KEY-----\nYWJj\n-----END PUBLIC KEY-----\n"
HELPER = b"synthetic helper sources\n"


class Fixture(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.count = 0

    def layout(self, **options):
        self.count += 1
        return rehearsal.synthetic_layout(self.root / f"layout-{self.count}", HELPER, **options)


class RecordTests(Fixture):
    def setUp(self):
        super().setUp()
        self.layout_folder = self.layout(version="0.1.0")
        self.found = image_layout.inspect(self.layout_folder)
        self.public = self.root / "fixture.pub"
        self.public.write_bytes(KEY)
        self.output = self.root / "signatures"
        self.key, self.signers = rehearsal.authority(self.root, "release-test")

    def endorse(self, rehearse=True, key=None):
        signing.prepare(self.found, self.public, self.output, "a" * 40, rehearsal=rehearse)
        files = (self.output / "cosign.pub", self.output / "release.json")
        rehearsal.ssh_sign(key or self.key, verify_image.NAMESPACE, *files)

    def pinned(self):
        pin = signing.file_sha256(self.signers)
        return patch.object(signing, "RELEASE_SIGNERS_SHA256", pin)

    def test_the_record_binds_the_layout_the_commit_and_the_key(self):
        signing.prepare(self.found, self.public, self.output, "a" * 40)
        record = json.loads((self.output / "release.json").read_bytes())
        expected = {
            "version": "0.1.0",
            "revision": "a" * 40,
            "purpose": "release",
            "cosign_pub_sha256": hashlib.sha256(KEY).hexdigest(),
            "repositories": {
                "ghcr": "ghcr.io/clevermischief/kit-and-bard",
                "hub": "docker.io/clevermischief/kit-and-bard",
            },
            "index": self.found.digest,
            "platforms": self.found.platforms,
            "sha256": {"helper-sources.zip": hashlib.sha256(HELPER).hexdigest()},
        }
        self.assertEqual(record, expected)
        self.assertEqual((self.output / "cosign.pub").read_bytes(), KEY)
        self.assertEqual(
            sorted(path.name for path in self.output.iterdir()),
            sorted(["cosign.pub", "release.json"]),
        )

    def test_private_material_is_never_copied(self):
        self.public.write_bytes(cosign.ENCRYPTED + b"\n")
        with self.assertRaisesRegex(ValueError, "public key"):
            signing.prepare(self.found, self.public, self.output, "a" * 40)
        self.assertFalse(self.output.exists())

    def test_an_invalid_commit_is_refused_before_anything_is_written(self):
        with self.assertRaisesRegex(ValueError, "revision"):
            signing.prepare(self.found, self.public, self.output, "main")
        self.assertFalse(self.output.exists())

    def test_a_release_needs_the_pinned_signers_file(self):
        self.endorse(rehearse=False)
        self.assertRegex(signing.RELEASE_SIGNERS_SHA256, "^([0-9a-f]{64})?$")
        # A test key is never the pinned one, whether or not the real pin is set yet.
        with self.assertRaisesRegex(ValueError, "independently trusted"):
            signing.check_endorsement(self.output, self.signers, self.found)
        for pin in ("", "0" * 64):
            with self.subTest(pin=pin), patch.object(signing, "RELEASE_SIGNERS_SHA256", pin):
                with self.assertRaisesRegex(ValueError, "independently trusted"):
                    signing.check_endorsement(self.output, self.signers, self.found)
        with self.pinned():
            claim = signing.check_endorsement(self.output, self.signers, self.found)
        raw = (self.output / "release.json").read_bytes()
        self.assertEqual(claim, ("release", hashlib.sha256(raw).hexdigest()))
        self.assertEqual(
            signing.annotations(claim),
            ["-a", "kitandbard-purpose=release", "-a", "kitandbard-release-sha256=" + claim[1]],
        )

    def test_a_release_check_refuses_a_rehearsal_record(self):
        self.endorse(rehearse=True)
        claim = signing.check_endorsement(self.output, self.signers, self.found, rehearsal=True)
        self.assertEqual(claim[0], "test-only")
        with self.pinned(), self.assertRaisesRegex(ValueError, "purpose"):
            signing.check_endorsement(self.output, self.signers, self.found)

    def test_a_rehearsal_check_refuses_a_release_record(self):
        self.endorse(rehearse=False)
        with self.assertRaisesRegex(ValueError, "purpose"):
            signing.check_endorsement(self.output, self.signers, self.found, rehearsal=True)

    def test_both_endorsements_come_from_the_trusted_key(self):
        stranger, _ = rehearsal.authority(self.root, "stranger-test")
        self.endorse(key=stranger)
        with self.assertRaisesRegex(ValueError, "cosign.pub.sig is not"):
            signing.check_endorsement(self.output, self.signers, self.found, rehearsal=True)
        shutil.rmtree(self.output)
        self.endorse()
        (self.output / "release.json.sig").unlink()
        with self.assertRaises((ValueError, OSError)):
            signing.check_endorsement(self.output, self.signers, self.found, rehearsal=True)

    def test_the_endorsed_record_must_describe_this_layout(self):
        self.endorse()
        other = image_layout.inspect(self.layout(version="0.1.0", marker=b"other"))
        with self.assertRaisesRegex(ValueError, "does not match"):
            signing.check_endorsement(self.output, self.signers, other, rehearsal=True)
        # The same data in another layout of the file is a different file to sign.
        path = self.output / "release.json"
        path.write_bytes(json.dumps(json.loads(path.read_bytes())).encode())
        (self.output / "release.json.sig").unlink()
        rehearsal.ssh_sign(self.key, verify_image.NAMESPACE, path)
        with self.assertRaisesRegex(ValueError, "does not match"):
            signing.check_endorsement(self.output, self.signers, self.found, rehearsal=True)

    def test_the_private_key_stays_outside_source_layout_and_signatures(self):
        self.output.mkdir()
        outside = self.root / "private" / "cosign.key"
        signing.check_key_location(outside, self.layout_folder, self.output)
        (self.root / "private" / ".git").mkdir(parents=True)
        for key in (self.output / "cosign.key", self.layout_folder / "cosign.key", outside):
            with self.subTest(key=key), self.assertRaisesRegex(ValueError, "outside"):
                signing.check_key_location(key, self.layout_folder, self.output)


class CosignTests(Fixture):
    def setUp(self):
        super().setUp()
        self.public = self.root / "fixture.pub"
        self.public.write_bytes(KEY)
        self.output = self.root / "signatures"
        self.client = object.__new__(cosign.Cosign)
        self.client.env = {}
        self.client.folder = self.root
        self.client.binary = self.root / "fixture"
        self.found = image_layout.Layout(b"index", "sha256:" + "1" * 64, {}, "0.1.0", "2" * 64)
        self.claim = ("test-only", "5" * 64)

    def test_the_program_must_match_the_reviewed_digest(self):
        with self.assertRaisesRegex(ValueError, "official"):
            cosign.Cosign(self.public, self.root)
        self.assertEqual(
            sorted(cosign.BINARIES), ["cosign-linux-amd64", "cosign-windows-amd64.exe"]
        )
        for pin in cosign.BINARIES.values():
            self.assertRegex(pin, "^[0-9a-f]{64}$")

    def test_read_only_loopback(self):
        with cosign.endpoint(b"index") as ref:
            address, digest = ref.split("@")
            self.assertTrue(address.startswith("127.0.0.1:"))
            self.assertEqual(digest, "sha256:" + hashlib.sha256(b"index").hexdigest())
            path = cosign.PREFIX + "manifests/" + digest
            for method, url, code in (
                ("GET", path, 200),
                ("GET", "/cosign.key", 404),
                ("PUT", path, 501),
            ):
                connection = HTTPConnection(address.split("/")[0], timeout=3)
                try:
                    connection.request(method, url)
                    response = connection.getresponse()
                    self.assertEqual(response.status, code)
                    if code == 200:
                        self.assertEqual(response.read(), b"index")
                        self.assertEqual(response.getheader("Content-Type"), verify_image.INDEX)
                finally:
                    connection.close()

    def test_the_signature_is_a_referrer_of_its_index(self):
        paths = cosign.responses(b"reviewed", b"signature")
        subject = cosign.descriptor(b"reviewed", verify_image.INDEX)
        listing = json.loads(paths[cosign.PREFIX + "referrers/" + subject["digest"]][0])
        (entry,) = listing["manifests"]
        attached = json.loads(paths[cosign.PREFIX + "manifests/" + entry["digest"]][0])
        self.assertEqual(attached["subject"], subject)
        self.assertEqual(attached["layers"], [cosign.descriptor(b"signature", cosign.BUNDLE)])

    def test_signing_has_no_upload_and_no_public_service(self):
        with patch.object(self.client, "run") as run:
            self.client.sign(b"index", ["-a", "purpose=test"], self.public, self.output)
        args = run.call_args.args
        self.assertEqual(args[0], "sign")
        self.assertIn("--upload=false", args)
        self.assertEqual(args[args.index("--bundle") + 1], self.output)
        self.assertEqual(args[args.index("--signing-config") + 1], "config.json")
        self.assertEqual(args[args.index("--trusted-root") + 1], "root.json")
        self.assertTrue(args[-1].startswith("127.0.0.1:"))
        self.assertTrue(args[-1].endswith("@sha256:" + hashlib.sha256(b"index").hexdigest()))
        self.assertNotIn("https:", json.dumps([cosign.CONFIG, verify_image.ROOT]))
        self.assertEqual(cosign.CONFIG["rekorTlogConfig"], {})
        self.assertEqual(cosign.CONFIG["tsaConfig"], {})

    def test_a_real_password_never_passes_through_the_environment(self):
        with patch.object(subprocess, "run") as run, patch.dict(os.environ, COSIGN_PASSWORD="x"):
            self.client.run("sign")
            self.assertNotIn("COSIGN_PASSWORD", run.call_args.kwargs["env"])
            self.assertIsNone(run.call_args.kwargs["stdin"])
            self.client.run("sign", password="generated for a test")
            self.assertEqual(run.call_args.kwargs["env"]["COSIGN_PASSWORD"], "generated for a test")
            self.assertEqual(run.call_args.kwargs["stdin"], subprocess.DEVNULL)

    def test_the_key_must_be_protected_and_match_the_endorsed_one(self):
        key = self.root / "fixture.key"
        key.write_bytes(b"not a key")
        with self.assertRaisesRegex(ValueError, "password-protected"):
            self.client.check_key(key, self.public)
        key.write_bytes(cosign.ENCRYPTED + b"\nfixture")
        with patch.object(subprocess, "run") as run:
            run.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "Empty"):
                self.client.check_key(key, self.public)
            run.return_value.returncode = 1
            run.return_value.stdout = b"wrong"
            with self.assertRaisesRegex(ValueError, "match"):
                self.client.check_key(key, self.public)

    def test_no_bundle_is_left_after_a_failed_verification(self):
        client = Mock(folder=self.root)
        client.verify.side_effect = ValueError("unverified")
        client.sign.side_effect = lambda *args: args[3].write_bytes(b"fixture")
        self.output.mkdir()
        with self.assertRaisesRegex(ValueError, "unverified"):
            signing.sign_image(client, self.found, self.output, self.claim, self.public)
        self.assertEqual(list(self.output.iterdir()), [])
        client.verify.side_effect = None
        signing.sign_image(client, self.found, self.output, self.claim, self.public)
        self.assertEqual((self.output / "image.sigstore.json").read_bytes(), b"fixture")

    def test_an_existing_bundle_is_never_replaced(self):
        self.output.mkdir()
        path = self.output / "image.sigstore.json"
        path.write_bytes(b"prior")
        client = Mock(folder=self.root)
        with self.assertRaises(FileExistsError):
            signing.sign_image(client, self.found, self.output, self.claim, self.public)
        client.check_key.assert_not_called()
        client.sign.assert_not_called()
        self.assertEqual(path.read_bytes(), b"prior")


class PublishedKeyTests(unittest.TestCase):
    """The signers file in the source, the pin and the release-key page name one key."""

    def test_the_tracked_signers_file_is_the_pinned_one_and_the_page_shows_it(self):
        raw = (ROOT / "deploy/release/kitandbard_allowed_signers").read_bytes()
        self.assertEqual(hashlib.sha256(raw).hexdigest(), signing.RELEASE_SIGNERS_SHA256)
        principal, kind, key = raw.decode().split()
        self.assertEqual((principal, kind), ("kitandbard-release", "ssh-ed25519"))
        self.assertEqual(raw.count(b"\n"), 1)
        # An OpenSSH fingerprint is the unpadded base64 of the SHA-256 of the key bytes.
        digest = hashlib.sha256(base64.b64decode(key, validate=True)).digest()
        fingerprint = "SHA256:" + base64.b64encode(digest).decode().rstrip("=")
        page = (ROOT / "docs/public/release-key.md").read_text(encoding="utf-8")
        for shown in (raw.decode().strip(), signing.RELEASE_SIGNERS_SHA256, fingerprint):
            self.assertEqual(page.count(shown), 1, shown)
        address = "https://kitandbard.com/release-key/"
        self.assertIn(f"({address}kitandbard_allowed_signers)", page)
        self.assertIn(f"({address})", (ROOT / "INSTALL.md").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
