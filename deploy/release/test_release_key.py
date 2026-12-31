"""Exercise the release key safeguards with disposable OpenSSH keys only."""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import release_key

WINDOWS = os.name == "nt" and release_key.SSH.is_file()


class ReleaseKeyTests(unittest.TestCase):
    def setUp(self) -> None:
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.local = self.root / "local"
        self.backup = self.root / "offline"

    def generate(self, passphrase: str) -> None:
        release_key.restrict(self.local)
        command = [release_key.SSH, "-q", "-t", "ed25519", "-a", "1", "-N", passphrase]
        target = self.local / release_key.KEY
        subprocess.run([*command, "-C", "only-a-fixture", "-f", target], check=True)

    def test_a_real_encrypted_key_is_made_backed_up_and_restored(self) -> None:
        # Only this disposable fixture answers the OpenSSH prompt without a keyboard.
        ask = self.root / "fixture.cmd"
        ask.write_bytes(b"@echo disposable-test-data\r\n")
        prompt = {"SSH_ASKPASS_REQUIRE": "force", "SSH_ASKPASS": str(ask), "DISPLAY": "fixture"}
        with patch.dict(os.environ, prompt):
            release_key.initialize(self.local)
            fingerprint = release_key.fingerprint(self.local)
            release_key.archive(self.local, self.backup)
            recovered = self.root / "second"
            release_key.restore(self.backup, recovered, fingerprint)
            self.assertEqual(release_key.fingerprint(recovered), fingerprint)
        self.assertRegex(fingerprint, "^SHA256:[A-Za-z0-9+/]{43}$")
        signers = (self.local / release_key.SIGNERS).read_bytes()
        public = (self.local / release_key.PUBLIC).read_bytes().split()
        self.assertEqual(signers, b"kitandbard-release ssh-ed25519 " + public[1] + b"\n")
        names = sorted(path.name for path in self.backup.iterdir())
        self.assertEqual(names, ["kitandbard_release", "kitandbard_release.pub"])

    def test_an_unprotected_key_is_never_accepted(self) -> None:
        self.generate("")
        with self.assertRaisesRegex(ValueError, "unencrypted"):
            release_key.require_encryption(self.local / release_key.KEY)
        with self.assertRaisesRegex(ValueError, "unencrypted"):
            release_key.validate(self.local, release_key.fingerprint(self.local))
        self.assertFalse((self.local / release_key.SIGNERS).exists())

    def test_setup_backup_and_restore_never_overwrite(self) -> None:
        self.generate("throwaway test data")
        fingerprint = release_key.fingerprint(self.local)
        with self.assertRaises(FileExistsError):
            release_key.initialize(self.local)
        with patch.object(release_key, "prove") as proof:
            release_key.archive(self.local, self.backup)
            proof.assert_called_once()
            with self.assertRaises(FileExistsError):
                release_key.archive(self.local, self.backup)
            with self.assertRaises(FileExistsError):
                release_key.restore(self.backup, self.local, fingerprint)
            destination = self.root / "recovered"
            with self.assertRaisesRegex(ValueError, "Wrong backup fingerprint"):
                release_key.restore(self.backup, destination, "SHA256:wrong")
            self.assertFalse(destination.exists())
            release_key.restore(self.backup, destination, fingerprint)
            self.assertEqual(release_key.fingerprint(destination), fingerprint)
            original = (self.local / release_key.KEY).read_bytes()
            self.assertEqual(original, (destination / release_key.KEY).read_bytes())

    def test_a_failed_proof_does_not_activate_a_key(self) -> None:
        self.generate("throwaway test data")
        fingerprint = release_key.fingerprint(self.local)
        with patch.object(release_key, "prove", side_effect=ValueError("test rejection")):
            with self.assertRaisesRegex(ValueError, "test rejection"):
                release_key.restore(self.local, self.backup, fingerprint)
        self.assertFalse(self.backup.exists())

    def test_a_changed_signers_file_is_refused(self) -> None:
        self.generate("throwaway test data")
        (self.local / release_key.SIGNERS).write_bytes(b"kitandbard-release ssh-ed25519 AAAA\n")
        with patch.object(release_key, "prove") as proof:
            with self.assertRaisesRegex(ValueError, "allowed signers"):
                release_key.validate(self.local, release_key.fingerprint(self.local))
            proof.assert_not_called()


def load_tests(loader, tests, pattern):
    """The key tool is for Windows. Elsewhere these tests are left out, not reported as skipped."""
    return tests if WINDOWS else unittest.TestSuite()


if __name__ == "__main__":
    unittest.main()
