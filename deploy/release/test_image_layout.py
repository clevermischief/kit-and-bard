"""Offline checks that a local image layout is read byte for byte before anything names it."""

import hashlib
import json
from pathlib import Path
import shutil
import tempfile
import unittest

import image_layout
import rehearsal
import verify_image

HELPER = b"synthetic helper sources\n"
GZIP = "application/vnd.oci.image.layer.v1.tar+gzip"


class Fixture(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.count = 0

    def layout(self, **options):
        self.count += 1
        return rehearsal.synthetic_layout(self.root / f"layout-{self.count}", HELPER, **options)

    def top(self, folder):
        return json.loads((folder / "index.json").read_bytes())["manifests"][0]

    def reindex(self, folder, entries):
        """Point the layout at a new index that lists these entries."""
        index = {"schemaVersion": 2, "mediaType": verify_image.INDEX, "manifests": entries}
        top = rehearsal.write_blob(folder, json.dumps(index).encode(), verify_image.INDEX)
        document = {"schemaVersion": 2, "manifests": [top]}
        (folder / "index.json").write_bytes(json.dumps(document).encode())

    def entries(self, folder):
        blob = folder / "blobs" / "sha256" / self.top(folder)["digest"][7:]
        return json.loads(blob.read_bytes())["manifests"]

    def mixed(self, first, second):
        """The amd64 image of one layout beside the arm64 image of another."""
        for path in (second / "blobs" / "sha256").iterdir():
            shutil.copyfile(path, first / "blobs" / "sha256" / path.name)
        self.reindex(first, [self.entries(first)[0], self.entries(second)[1]])
        return first


class LayoutTests(Fixture):
    def test_reads_the_index_both_platforms_and_the_helper_digest(self):
        folder = self.layout(version="0.1.0")
        found = image_layout.inspect(folder)
        blob = folder / "blobs" / "sha256" / self.top(folder)["digest"][7:]
        self.assertEqual(found.index, blob.read_bytes())
        self.assertEqual(found.digest, "sha256:" + hashlib.sha256(blob.read_bytes()).hexdigest())
        listed = {
            entry["platform"]["os"] + "/" + entry["platform"]["architecture"]: entry["digest"]
            for entry in json.loads(blob.read_bytes())["manifests"]
        }
        self.assertEqual(found.platforms, listed)
        self.assertEqual(sorted(listed), ["linux/amd64", "linux/arm64"])
        self.assertEqual(found.version, "0.1.0")
        self.assertEqual(found.helper_sha256, hashlib.sha256(HELPER).hexdigest())

    def test_the_same_input_gives_the_same_digest(self):
        first, second = (image_layout.inspect(self.layout()) for _ in range(2))
        self.assertEqual(first, second)
        other = image_layout.inspect(self.layout(marker=b"other"))
        self.assertNotEqual(first.digest, other.digest)

    def test_every_changed_or_missing_blob_is_refused(self):
        names = sorted(path.name for path in (self.layout() / "blobs" / "sha256").iterdir())
        self.assertEqual(len(names), 7)
        for name in names:
            changed = self.layout() / "blobs" / "sha256" / name
            data = changed.read_bytes()
            changed.write_bytes(data[:-1] + bytes([data[-1] ^ 1]))
            with self.subTest(changed=name), self.assertRaisesRegex(ValueError, "Changed blob"):
                image_layout.inspect(changed.parents[2])
            resized = self.layout() / "blobs" / "sha256" / name
            resized.write_bytes(data + b" ")
            with self.subTest(resized=name), self.assertRaisesRegex(ValueError, "resized"):
                image_layout.inspect(resized.parents[2])
            missing = self.layout() / "blobs" / "sha256" / name
            missing.unlink()
            with self.subTest(missing=name), self.assertRaisesRegex(ValueError, "Missing"):
                image_layout.inspect(missing.parents[2])

    def test_only_the_two_release_platforms(self):
        folder = self.layout()
        amd64, arm64 = self.entries(folder)
        attestation = dict(arm64, platform={"os": "unknown", "architecture": "unknown"})
        cases = {
            "attestations": ([amd64, arm64, attestation], "Unexpected index entry"),
            "one platform": ([amd64], "must hold"),
            "twice": ([amd64, amd64], "twice"),
            "relabelled": ([amd64, dict(amd64, platform=arm64["platform"])], "another platform"),
        }
        for name, (entries, message) in cases.items():
            self.reindex(folder, entries)
            with self.subTest(case=name), self.assertRaisesRegex(ValueError, message):
                image_layout.inspect(folder)
        self.reindex(folder, [amd64, arm64])
        image_layout.inspect(folder)

    def test_a_single_image_is_not_a_release_layout(self):
        folder = self.layout()
        document = {"schemaVersion": 2, "manifests": [self.entries(folder)[0]]}
        (folder / "index.json").write_bytes(json.dumps(document).encode())
        with self.assertRaisesRegex(ValueError, "multi-platform"):
            image_layout.inspect(folder)

    def test_both_platforms_must_agree_on_version_and_helper_sources(self):
        other_version = self.mixed(self.layout(), self.layout(version="9.9.9"))
        with self.assertRaisesRegex(ValueError, "differ in version or helper"):
            image_layout.inspect(other_version)
        self.count += 1
        other = rehearsal.synthetic_layout(self.root / f"layout-{self.count}", b"other sources\n")
        with self.assertRaisesRegex(ValueError, "differ in version or helper"):
            image_layout.inspect(self.mixed(self.layout(), other))

    def test_an_image_must_record_its_helper_sources(self):
        folder = self.layout()
        for files, media, message in (
            ({"marker": b"no digest"}, GZIP, "does not record"),
            ({image_layout.HELPER_PATH: b"not a digest\n"}, GZIP, "does not record"),
            ({"marker": b"x"}, "application/vnd.oci.image.layer.v1.tar+zstd", "Unsupported layer"),
        ):
            entries = []
            for entry in self.entries(folder):
                blobs = folder / "blobs" / "sha256"
                manifest = json.loads((blobs / entry["digest"][7:]).read_bytes())
                manifest["layers"] = [rehearsal.write_blob(folder, rehearsal.layer(files), media)]
                stored = rehearsal.write_blob(
                    folder, json.dumps(manifest).encode(), verify_image.MANIFEST
                )
                entries.append(dict(stored, platform=entry["platform"]))
            self.reindex(folder, entries)
            with self.subTest(files=files), self.assertRaisesRegex(ValueError, message):
                image_layout.inspect(folder)

    def test_a_later_layer_replaces_an_earlier_file(self):
        folder = self.layout()
        blobs = folder / "blobs" / "sha256"
        manifest = json.loads((blobs / self.entries(folder)[0]["digest"][7:]).read_bytes())
        replaced = rehearsal.layer({"./" + image_layout.HELPER_PATH: b"later\n"})
        manifest["layers"].append(rehearsal.write_blob(folder, replaced, GZIP))
        found = image_layout.image_file(folder, manifest, image_layout.HELPER_PATH)
        self.assertEqual(found, b"later\n")


if __name__ == "__main__":
    unittest.main()
