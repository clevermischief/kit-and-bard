"""Prepare, sign and verify the release record and image signature of a local OCI layout.

Usage: python -B deploy/release/image_signing.py prepare <layout> <new folder> --public <cosign.pub>
           --version <version> --revision <full commit> --helper-sources <helper-sources.zip>
       python -B deploy/release/image_signing.py sign <layout> <folder> --cosign <program>
           --signers <trusted signers file> --key <cosign.key>
       python -B deploy/release/image_signing.py verify <layout> <folder> --cosign <program>
           --signers <trusted signers file>

prepare writes cosign.pub and release.json for review. The release key then endorses both
by hand with ssh-keygen. sign checks those endorsements before it asks for the Cosign
password. Nothing here pushes an image, uploads a signature or contacts a public service.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

import downloads
import image_cosign
import image_layout
import release_key
from verify_image import BUNDLE, HELPER_SOURCES, PUBLIC, PURPOSE, RECORD, RECORD_HASH
import verify_image

# SHA-256 of the one trusted signers file. A real signature is made or accepted only with
# exactly that file. An empty value would refuse every real signature.
RELEASE_SIGNERS_SHA256 = "35e7b14d1bf342a3d57f4f4e94e04b00e94ca2e3f07e2b48b2801059b7ce3db5"
KEY_FILE = re.compile(
    rb"-----BEGIN PUBLIC KEY-----\r?\n[A-Za-z0-9+/=\r\n]+-----END PUBLIC KEY-----\r?\n?"
)
ROOT = Path(__file__).resolve().parents[2]


def file_sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def record(layout, key, revision, rehearsal):
    """Everything a recipient needs to tie one image to one source commit and one key."""
    if not KEY_FILE.fullmatch(key):
        raise ValueError("Expected a Cosign public key only")
    return {
        "version": layout.version,
        "revision": revision,
        "purpose": "test-only" if rehearsal else "release",
        "cosign_pub_sha256": hashlib.sha256(key).hexdigest(),
        "repositories": verify_image.REPOSITORIES,
        "index": layout.digest,
        "platforms": layout.platforms,
        "sha256": {HELPER_SOURCES: layout.helper_sha256},
    }


def serialize(data):
    return (json.dumps(data, sort_keys=True, indent=2) + "\n").encode()


def prepare(layout, public, output, revision, rehearsal=False):
    key = public.read_bytes()
    data = record(layout, key, revision, rehearsal)
    verify_image.check_record(data, key, data["purpose"])
    output.mkdir(parents=True)
    (output / PUBLIC).write_bytes(key)
    (output / RECORD).write_bytes(serialize(data))


def check_endorsement(folder, signers, layout, rehearsal=False):
    """Accept the pair only when the release key signed it and it describes this exact layout."""
    pinned = RELEASE_SIGNERS_SHA256 and file_sha256(signers) == RELEASE_SIGNERS_SHA256
    if not rehearsal and not pinned:
        raise ValueError("Expected the independently trusted release signers file")
    purpose = "test-only" if rehearsal else "release"
    endorsed, files = verify_image.endorsements(folder, signers, purpose)
    expected = record(layout, files[PUBLIC], endorsed["revision"], rehearsal)
    if files[RECORD] != serialize(expected):
        raise ValueError("Release record does not match the reviewed layout and signing key")
    return purpose, hashlib.sha256(files[RECORD]).hexdigest()


def annotations(claim):
    """What the signature itself must state: its purpose and the exact record it belongs to."""
    purpose, record_hash = claim
    return ["-a", f"{PURPOSE}={purpose}", "-a", f"{RECORD_HASH}={record_hash}"]


def verify_signature(client, layout, folder, claim):
    """Two independent readings: as a registry would attach it, and as a recipient checks it."""
    client.verify(layout.index, annotations(claim), folder / PUBLIC, folder / BUNDLE)
    bundle = (folder / BUNDLE).read_bytes()
    verify_image.check_statement(bundle, layout.digest, claim[1], claim[0])
    with tempfile.TemporaryDirectory(dir=client.folder) as temp:
        key = (folder / PUBLIC).read_bytes()
        verify_image.verify_bundle(client.binary, Path(temp), layout.index, key, bundle)


def sign_image(client, layout, folder, claim, key, password=None):
    """Write the bundle only after it verified. An existing bundle is never replaced."""
    target = folder / BUNDLE
    if target.exists() or target.is_symlink():
        raise FileExistsError(target)
    client.check_key(key, folder / PUBLIC, password)
    with tempfile.TemporaryDirectory(dir=client.folder) as temp:
        staged = Path(temp) / BUNDLE
        client.sign(layout.index, annotations(claim), key, staged, password)
        client.verify(layout.index, annotations(claim), folder / PUBLIC, staged)
        with target.open("xb") as stream:
            stream.write(staged.read_bytes())


def scratch(parent):
    """A working folder for Cosign that only the current user can open."""
    folder = Path(parent) / "scratch"
    if os.name == "nt":
        release_key.restrict(folder)
    else:
        folder.mkdir(mode=0o700)
    return folder


def check_key_location(key, layout, output):
    inside = key.is_relative_to(output) or key.is_relative_to(layout)
    if inside or any((parent / ".git").exists() for parent in key.parents):
        raise ValueError("Keep the private key outside source, layout and signature folders")


def run_prepare(args, layout):
    with args.helper_sources.open("rb") as stream:
        if hashlib.file_digest(stream, "sha256").hexdigest() != layout.helper_sha256:
            raise ValueError("helper-sources.zip is not the archive both images record")
    if layout.version != args.version:
        raise ValueError(f"The images are labelled {layout.version}, not {args.version}")
    downloads.candidate(ROOT, args.version, args.revision)
    prepare(layout, args.public, args.folder, args.revision)
    print("Unsigned release record and public key ready for manual review.")


def main():
    parser = argparse.ArgumentParser(description="Sign or verify a local release image layout.")
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("prepare", "sign", "verify"):
        command = commands.add_parser(name)
        command.add_argument("layout", type=Path)
        command.add_argument("folder", type=Path)
        if name == "prepare":
            command.add_argument("--public", type=Path, required=True)
            command.add_argument("--version", required=True)
            command.add_argument("--revision", required=True)
            command.add_argument("--helper-sources", type=Path, required=True)
        else:
            command.add_argument("--cosign", type=Path, required=True)
            command.add_argument("--signers", type=Path, required=True)
        if name == "sign":
            command.add_argument("--key", type=Path, required=True)
    args = parser.parse_args()
    folder = args.layout.resolve(strict=True)
    layout = image_layout.inspect(folder)
    if args.command == "prepare":
        run_prepare(args, layout)
        return
    with tempfile.TemporaryDirectory(prefix="kitandbard-offline-") as temp:
        client = image_cosign.Cosign(args.cosign, scratch(temp))
        output = args.folder.resolve(strict=True)
        claim = check_endorsement(output, args.signers.resolve(strict=True), layout)
        if args.command == "sign":
            key = args.key.resolve(strict=True)
            check_key_location(key, folder, output)
            sign_image(client, layout, output, claim, key)
        verify_signature(client, layout, output, claim)
    print("Verified the endorsed Cosign signature locally. No publication or transparency log.")
    print("Image index", layout.digest)


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        step = f"{Path(error.cmd[0]).name} {error.cmd[1]}"
        raise SystemExit(f"Signing or verification failed at {step} (exit {error.returncode}).")
    except (OSError, ValueError, LookupError, subprocess.SubprocessError) as error:
        raise SystemExit(f"Stopped. {error}")
