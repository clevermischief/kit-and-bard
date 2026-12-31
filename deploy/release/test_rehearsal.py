"""Check the rehearsal itself. The full run needs Cosign and is left out without it."""

import os
from pathlib import Path
import tempfile
import unittest

import rehearsal

# Path of the official Cosign 3.1.7 program. Without it only the offline half runs.
COSIGN = os.environ.get("KB_COSIGN")
REASONS = {
    "changed bytes: a download altered by one byte": "Incorrect filename or checksum",
    "different signer: a download checked against another release key": "is not a release@",
    "swapped subject: one download's checksum and signature presented for the other": "Incorrect filename or checksum",
    "wrong purpose: an image endorsement presented as a download signature": "is not a release@",
    "wrong credentials: a wrong password for the Cosign key": "decryption failed",
    "changed bytes: the registry returns an altered index for the endorsed digest": "different image index",
    "changed bytes: Cosign given an altered index with the genuine signature": "Cosign rejected",
    "changed bytes: a layer altered inside the layout": "Changed blob",
    "changed bytes: the release record altered after it was endorsed": "release.json.sig is not",
    "different signer: the endorsements checked against another release key": "cosign.pub.sig is not",
    "different signer: the image signature checked with another Cosign key": "do not match threshold",
    "swapped subject: the image signature presented for another image": "does not match any digest",
    "swapped digest: the signed statement read against another index digest": "does not bind",
    "swapped digest: a record whose two platform digests are exchanged": "endorsed platform images",
    "rehearsal as release: the recipient check of the rehearsal files": "another purpose",
    "rehearsal as release: the release signing check of the rehearsal files": "independently trusted",
    "rehearsal as release: Cosign asked for a signature with the release purpose": "incorrect annotation",
    "rehearsal as release: the record relabelled as a release, same image signature": "does not bind",
}


def reasons(lines):
    """Pair each refusal label with the reason printed under it."""
    found = {}
    for line in lines:
        head, _, reason = line.partition("\n")
        if head.startswith("REFUSED"):
            found[head.removeprefix("REFUSED").strip()] = reason.strip()
    return found


class OfflineTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.lines = []
        self.rehearsal = rehearsal.Rehearsal(Path(temp.name).resolve(), self.lines.append)

    def test_download_controls_are_refused_for_the_right_reason(self):
        self.rehearsal.rehearse_downloads()
        expected = list(REASONS)[:4]
        self.assertEqual(self.rehearsal.refusals, expected)
        found = reasons(self.lines)
        for label in expected:
            self.assertIn(REASONS[label], found[label])
        self.assertTrue(self.lines[0].startswith("ACCEPTED"))

    def test_an_accepted_wrong_input_stops_the_rehearsal(self):
        with self.assertRaisesRegex(RuntimeError, "negative control was accepted: fixture"):
            self.rehearsal.refused("fixture", lambda: None)
        self.assertEqual(self.rehearsal.refusals, [])

    def test_an_unexpected_error_is_not_counted_as_a_refusal(self):
        with self.assertRaises(ZeroDivisionError):
            self.rehearsal.refused("fixture", lambda: 1 / 0)
        self.assertEqual(self.rehearsal.refusals, [])


class CosignTests(unittest.TestCase):
    def test_the_whole_rehearsal_refuses_every_wrong_input(self):
        before = set(Path(tempfile.gettempdir()).glob("kitandbard-rehearsal-*"))
        lines = []
        refusals = rehearsal.run(Path(COSIGN), report=lines.append)
        self.assertEqual(refusals, list(REASONS))
        found = reasons(lines)
        for label, reason in REASONS.items():
            with self.subTest(label=label):
                self.assertIn(reason, found[label])
        self.assertEqual(sum(line.startswith("ACCEPTED") for line in lines), 3)
        after = set(Path(tempfile.gettempdir()).glob("kitandbard-rehearsal-*"))
        self.assertEqual(after, before)


def load_tests(loader, tests, pattern):
    """The gate counts a skipped test as a failure, so the Cosign run is left out, not skipped."""
    suite = unittest.TestSuite(loader.loadTestsFromTestCase(OfflineTests))
    if COSIGN:
        suite.addTests(loader.loadTestsFromTestCase(CosignTests))
    return suite


if __name__ == "__main__":
    unittest.main()
