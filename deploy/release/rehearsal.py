"""Rehearse release signing end to end with keys that are made and destroyed here.

Usage: python -B deploy/release/rehearsal.py --cosign <Cosign 3.1.7 program> [--layout <folder>]

Makes throwaway OpenSSH and Cosign keys in a temporary folder, builds a tiny two-platform
image layout, then signs and verifies the downloads and the image the way a release does.
It then presents changed bytes, another signer, swapped subjects and a rehearsal signature
dressed as a release, and stops unless every one is refused. --layout rehearses on a real
local layout as well. Nothing is kept, nothing leaves this computer and no real key is read.
"""

import argparse
from functools import partial
import gzip
import hashlib
import io
import json
from pathlib import Path
import secrets
import shutil
import subprocess
import tarfile
import tempfile

import downloads
import image_cosign
import image_layout
import image_signing
import verify_image
from verify_image import BUNDLE, HELPER_SOURCES, INDEX, MANIFEST, NAMESPACE, PUBLIC, RECORD

VERSION = "0.0.0-rehearsal"
REVISION = "0" * 40
REFUSALS = (ValueError, OSError, LookupError, subprocess.SubprocessError)


def write_blob(layout, data, media):
    """Store bytes under their SHA-256 and return the descriptor that points at them."""
    digest = hashlib.sha256(data).hexdigest()
    (layout / "blobs" / "sha256" / digest).write_bytes(data)
    return {"mediaType": media, "digest": "sha256:" + digest, "size": len(data)}


def layer(files):
    """A gzip layer with fixed dates, so the same input always gives the same digest."""
    buffer = io.BytesIO()
    with gzip.GzipFile(fileobj=buffer, mode="wb", mtime=0) as packed:
        with tarfile.open(fileobj=packed, mode="w") as archive:
            for name, data in files.items():
                entry = tarfile.TarInfo(name)
                entry.size = len(data)
                archive.addfile(entry, io.BytesIO(data))
    return buffer.getvalue()


def synthetic_layout(folder, helper, version=VERSION, marker=b"rehearsal"):
    """A two-platform OCI layout made of a few bytes. It is not a runnable image."""
    (folder / "blobs" / "sha256").mkdir(parents=True)
    (folder / "oci-layout").write_bytes(b'{"imageLayoutVersion":"1.0.0"}')
    line = downloads.checksum(HELPER_SOURCES, helper)
    entries = []
    for platform in verify_image.PLATFORMS:
        system, architecture = platform.split("/")
        files = {image_layout.HELPER_PATH: line, "marker": marker + platform.encode()}
        packed = write_blob(folder, layer(files), "application/vnd.oci.image.layer.v1.tar+gzip")
        labels = {image_layout.VERSION_LABEL: version}
        config = {"os": system, "architecture": architecture, "config": {"Labels": labels}}
        stored = write_blob(
            folder, json.dumps(config).encode(), "application/vnd.oci.image.config.v1+json"
        )
        manifest = {"schemaVersion": 2, "mediaType": MANIFEST, "config": stored, "layers": [packed]}
        entry = write_blob(folder, json.dumps(manifest).encode(), MANIFEST)
        entries.append(dict(entry, platform={"os": system, "architecture": architecture}))
    index = {"schemaVersion": 2, "mediaType": INDEX, "manifests": entries}
    top = write_blob(folder, json.dumps(index).encode(), INDEX)
    (folder / "index.json").write_bytes(
        json.dumps({"schemaVersion": 2, "manifests": [top]}).encode()
    )
    return folder


def authority(folder, name):
    """A throwaway OpenSSH key without a passphrase and the signers file that trusts it."""
    key = folder / name
    command = [verify_image.ssh_keygen(), "-q", "-t", "ed25519", "-N", "", "-C", "test-only"]
    subprocess.run([*command, "-f", key], check=True, stdin=subprocess.DEVNULL)
    public = b" ".join((folder / (name + ".pub")).read_bytes().split()[:2])
    signers = folder / (name + "-signers")
    signers.write_bytes(verify_image.SIGNER.encode() + b" " + public + b"\n")
    return key, signers


def ssh_sign(key, namespace, *files):
    command = [verify_image.ssh_keygen(), "-Y", "sign", "-f", key, "-n", namespace, *files]
    subprocess.run(command, check=True, capture_output=True, stdin=subprocess.DEVNULL)


class Rehearsal:
    def __init__(self, folder, report=print):
        self.folder = folder
        self.report = report
        self.refusals = []
        self.synthetic = True
        self.helper = b"synthetic helper sources\n"
        (folder / HELPER_SOURCES).write_bytes(self.helper)
        self.key, self.signers = authority(folder, "release-test")
        _, self.stranger = authority(folder, "stranger-test")

    def accepted(self, label):
        self.report(f"ACCEPTED  {label}")

    def refused(self, label, check, *args, **kwargs):
        """Run a check that must fail and record why it did."""
        try:
            check(*args, **kwargs)
        except REFUSALS as error:
            reason = str(error)
            if isinstance(error, subprocess.CalledProcessError):
                detail = (error.stderr or b"").decode(errors="replace").strip().splitlines()
                reason = f"exit {error.returncode}: {detail[-1] if detail else 'no message'}"
            self.refusals.append(label)
            self.report(f"REFUSED   {label}\n          {type(error).__name__}: {reason}")
            return
        raise RuntimeError(f"A negative control was accepted: {label}")

    def rehearse_downloads(self):
        """The source archive and helper sources: checksums signed for the download purpose."""
        files = {downloads.source_name(VERSION): b"synthetic source\n", HELPER_SOURCES: self.helper}
        folder = self.folder / "downloads"
        folder.mkdir()
        for name, data in files.items():
            downloads.write_pair(folder, name, data)
        ssh_sign(self.key, downloads.NAMESPACE, *[folder / (name + ".sha256") for name in files])
        for name, data in files.items():
            downloads.verify_digest(folder, name, data, self.signers)
        self.accepted("both downloads, their checksums and their release signatures")
        check = downloads.verify_digest
        (source, data), (other, _) = files.items()
        label = "changed bytes: a download altered by one byte"
        self.refused(label, check, folder, source, data + b"x", self.signers)
        label = "different signer: a download checked against another release key"
        self.refused(label, check, folder, source, data, self.stranger)
        swapped = self.folder / "swapped"
        swapped.mkdir()
        for suffix in (".sha256", ".sha256.sig"):
            shutil.copyfile(folder / (other + suffix), swapped / (source + suffix))
        label = "swapped subject: one download's checksum and signature presented for the other"
        self.refused(label, check, swapped, source, data, self.signers)
        endorsed = self.folder / "endorsed"
        endorsed.mkdir()
        downloads.write_pair(endorsed, source, data)
        ssh_sign(self.key, NAMESPACE, endorsed / (source + ".sha256"))
        label = "wrong purpose: an image endorsement presented as a download signature"
        self.refused(label, check, endorsed, source, data, self.signers)

    def sign(self, client, layout):
        """Endorse a disposable Cosign key and sign the index with a recovered copy of it."""
        password = secrets.token_urlsafe(36)
        client.run("generate-key-pair", password=password)
        restored = client.folder / "restored.key"
        shutil.copyfile(client.folder / "cosign.key", restored)
        (client.folder / "cosign.key").unlink()
        output = self.folder / "signatures"
        image_signing.prepare(layout, client.folder / PUBLIC, output, REVISION, rehearsal=True)
        ssh_sign(self.key, NAMESPACE, output / PUBLIC, output / RECORD)
        claim = image_signing.check_endorsement(output, self.signers, layout, rehearsal=True)
        label = "wrong credentials: a wrong password for the Cosign key"
        self.refused(label, client.check_key, restored, output / PUBLIC, "wrong-test-password")
        image_signing.sign_image(client, layout, output, claim, restored, password)
        restored.unlink()
        image_signing.verify_signature(client, layout, output, claim)
        self.accepted("the endorsed key, the release record and the detached image signature")
        return output, claim

    def receive(self, client, served, folder, signers, purpose="test-only"):
        """What a recipient runs. A loopback address answers for the digest the record names."""
        name = verify_image.REPOSITORIES["ghcr"].split("/", 1)[1]
        digest = json.loads((folder / RECORD).read_bytes())["index"]
        paths = {f"/v2/{name}/manifests/{digest}": (served, INDEX)}
        with image_cosign.serve(paths) as address:
            read = partial(verify_image.fetch_index, endpoints={"ghcr": ("http://" + address, "")})
            helper = self.folder / HELPER_SOURCES if self.synthetic else None
            verify_image.verify(
                folder, signers, "ghcr", client.binary, read=read, purpose=purpose, helper=helper
            )

    def changed_bytes(self, client, layout, output):
        label = "changed bytes: the registry returns an altered index for the endorsed digest"
        self.refused(label, self.receive, client, layout.index + b" ", output, self.signers)
        work = Path(tempfile.mkdtemp(dir=self.folder))
        key, bundle = (output / PUBLIC).read_bytes(), (output / BUNDLE).read_bytes()
        check = verify_image.verify_bundle
        label = "changed bytes: Cosign given an altered index with the genuine signature"
        self.refused(label, check, client.binary, work, layout.index + b" ", key, bundle)
        damaged = synthetic_layout(self.folder / "damaged", self.helper)
        blobs = sorted((damaged / "blobs" / "sha256").iterdir())
        victim = next(path for path in blobs if path.read_bytes().startswith(b"\x1f\x8b"))
        data = victim.read_bytes()
        victim.write_bytes(data[:-1] + bytes([data[-1] ^ 1]))
        self.refused(
            "changed bytes: a layer altered inside the layout", image_layout.inspect, damaged
        )
        (output / "changed").mkdir()
        for name in (PUBLIC, PUBLIC + ".sig", RECORD + ".sig", BUNDLE):
            shutil.copyfile(output / name, output / "changed" / name)
        record = (output / RECORD).read_bytes().replace(REVISION.encode(), b"1" * 40)
        (output / "changed" / RECORD).write_bytes(record)
        label = "changed bytes: the release record altered after it was endorsed"
        self.refused(label, self.receive, client, layout.index, output / "changed", self.signers)

    def rehearse_image(self, client, layout):
        self.synthetic = layout.helper_sha256 == hashlib.sha256(self.helper).hexdigest()
        output, claim = self.sign(client, layout)
        flags = image_signing.annotations(claim)
        bundle, key = output / BUNDLE, output / PUBLIC
        self.receive(client, layout.index, output, self.signers)
        self.accepted("the recipient check against the index a registry returns")
        self.changed_bytes(client, layout, output)

        label = "different signer: the endorsements checked against another release key"
        self.refused(label, self.receive, client, layout.index, output, self.stranger)
        password = secrets.token_urlsafe(36)
        client.run("generate-key-pair", "--output-key-prefix", "wrong", password=password)
        label = "different signer: the image signature checked with another Cosign key"
        self.refused(label, client.verify, layout.index, flags, client.folder / "wrong.pub", bundle)

        folder = synthetic_layout(self.folder / "other", self.helper, marker=b"other")
        other = image_layout.inspect(folder)
        label = "swapped subject: the image signature presented for another image"
        self.refused(label, client.verify, other.index, flags, key, bundle)
        check = verify_image.check_statement
        label = "swapped digest: the signed statement read against another index digest"
        self.refused(label, check, bundle.read_bytes(), other.digest, claim[1], claim[0])
        exchanged = dict(zip(layout.platforms, reversed(layout.platforms.values())))
        label = "swapped digest: a record whose two platform digests are exchanged"
        self.forged(client, layout, output, label, "test-only", platforms=exchanged)

        label = "rehearsal as release: the recipient check of the rehearsal files"
        args = (client, layout.index, output, self.signers)
        self.refused(label, self.receive, *args, purpose="release")
        label = "rehearsal as release: the release signing check of the rehearsal files"
        self.refused(label, image_signing.check_endorsement, output, self.signers, layout)
        release = ["-a", flags[1].replace("test-only", "release"), *flags[2:]]
        label = "rehearsal as release: Cosign asked for a signature with the release purpose"
        self.refused(label, client.verify, layout.index, release, key, bundle)
        label = "rehearsal as release: the record relabelled as a release, same image signature"
        self.forged(client, layout, output, label, "release")

    def forged(self, client, layout, output, label, purpose, **changes):
        """Change the record, endorse it again with the test key, keep the old image signature."""
        folder = self.folder / f"forged-{len(self.refusals)}"
        folder.mkdir()
        record = dict(json.loads((output / RECORD).read_bytes()), purpose=purpose, **changes)
        (folder / RECORD).write_bytes(image_signing.serialize(record))
        for name in (PUBLIC, BUNDLE):
            shutil.copyfile(output / name, folder / name)
        ssh_sign(self.key, NAMESPACE, folder / PUBLIC, folder / RECORD)
        self.refused(
            label, self.receive, client, layout.index, folder, self.signers, purpose=purpose
        )


def run(cosign, layout=None, report=print):
    """Return the labels of every refusal seen. Raises when a wrong input is accepted."""
    with tempfile.TemporaryDirectory(prefix="kitandbard-rehearsal-") as temp:
        rehearsal = Rehearsal(Path(temp), report)
        rehearsal.rehearse_downloads()
        client = image_cosign.Cosign(cosign, image_signing.scratch(temp))
        folder = layout or synthetic_layout(Path(temp) / "layout", rehearsal.helper)
        rehearsal.rehearse_image(client, image_layout.inspect(folder))
        return rehearsal.refusals


def main():
    parser = argparse.ArgumentParser(description="Rehearse release signing with disposable keys.")
    parser.add_argument("--cosign", type=Path, required=True, help="Cosign 3.1.7 program")
    parser.add_argument("--layout", type=Path, help="also rehearse on this real local layout")
    args = parser.parse_args()
    refusals = run(args.cosign, args.layout.resolve(strict=True) if args.layout else None)
    print(
        f"Rehearsal passed. {len(refusals)} wrong inputs were refused. All test keys are deleted."
    )


if __name__ == "__main__":
    try:
        main()
    except (*REFUSALS, RuntimeError) as error:
        raise SystemExit(f"Rehearsal failed. {error}")
