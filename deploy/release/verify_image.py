"""Verify a Kit & Bard release image before you run it.

Usage: python3 -I -B deploy/release/verify_image.py <ghcr|hub> <folder> --signers <file>
           [--cosign <program>] [--docker] [--helper-sources <helper-sources.zip>]

<folder> holds the five verification files of one release: cosign.pub, cosign.pub.sig,
release.json, release.json.sig and image.sigstore.json. The signers file is the release
signing key you already trust. The checks run in this order and stop at the first failure:

1. OpenSSH: the release key signed cosign.pub and release.json for image signing.
2. The record names this key, both registries, one image index and its two platforms.
3. The registry you chose returns exactly the index the record names.
4. The detached signature names that index and that record, and Cosign accepts it with
   the endorsed key. Nothing is uploaded and no transparency log is asked.

Standard library only, Python 3.11 or newer. Needs ssh-keygen and Cosign 3.1.7.
"""

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request

SIGNER = "kitandbard-release"
NAMESPACE = "cosign@kitandbard.com"
REPOSITORIES = {
    "ghcr": "ghcr.io/clevermischief/kit-and-bard",
    "hub": "docker.io/clevermischief/kit-and-bard",
}
# Where each registry answers, and the only address allowed to hand out a read token.
ENDPOINTS = {
    "ghcr": ("https://ghcr.io", "https://ghcr.io/token"),
    "hub": ("https://registry-1.docker.io", "https://auth.docker.io/token"),
}
PLATFORMS = ("linux/amd64", "linux/arm64")
HELPER_SOURCES = "helper-sources.zip"
PUBLIC, RECORD, BUNDLE = "cosign.pub", "release.json", "image.sigstore.json"
INDEX = "application/vnd.oci.image.index.v1+json"
MANIFEST = "application/vnd.oci.image.manifest.v1+json"
PREDICATE = "https://sigstore.dev/cosign/sign/v1"
PURPOSE, RECORD_HASH = "kitandbard-purpose", "kitandbard-release-sha256"
# A trusted root with no certificate authority, log or timestamp service: only the key counts.
ROOT = {"mediaType": "application/vnd.dev.sigstore.trustedroot+json;version=0.1"}
VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?")
FIELDS = {
    "version": VERSION,
    "revision": re.compile("[0-9a-f]{40}"),
    "index": re.compile("sha256:[0-9a-f]{64}"),
    "cosign_pub_sha256": re.compile("[0-9a-f]{64}"),
    "purpose": re.compile("release|test-only"),
}
LIMIT = 1 << 20


def sha(data):
    return hashlib.sha256(data).hexdigest()


def read_json(raw):
    """A field given twice could show one value to a reviewer and another to a program."""

    def unique(pairs):
        if len(pairs) != len(dict(pairs)):
            raise ValueError("Duplicate JSON field")
        return dict(pairs)

    return json.loads(raw, object_pairs_hook=unique)


def ssh_keygen():
    """Windows keeps OpenSSH outside PATH for some shells. Elsewhere use the one on PATH."""
    system = Path(os.environ.get("SystemRoot", r"C:\Windows")) / "System32" / "OpenSSH"
    found = system / "ssh-keygen.exe"
    program = str(found) if os.name == "nt" and found.is_file() else shutil.which("ssh-keygen")
    if not program:
        raise ValueError("Install OpenSSH: ssh-keygen was not found")
    return program


def check_signature(signers, namespace, data, signature):
    """OpenSSH decides: these exact bytes, this purpose, the release key in the trusted file."""
    command = [ssh_keygen(), "-Y", "verify", "-f", signers, "-I", SIGNER, "-n", namespace]
    result = subprocess.run(
        [*command, "-s", signature], input=data, capture_output=True, timeout=30
    )
    if result.returncode:
        raise ValueError(f"{signature.name} is not a {namespace} signature by {SIGNER}")


def check_record(record, key, purpose="release"):
    """The record must name this purpose, this key, both registries and one two-platform image."""
    if set(record) != {*FIELDS, "repositories", "platforms", "sha256"}:
        raise ValueError("Unexpected fields in the release record")
    for name, pattern in FIELDS.items():
        if not isinstance(record[name], str) or not pattern.fullmatch(record[name]):
            raise ValueError(f"Invalid {name} in the release record")
    if record["purpose"] != purpose or record["cosign_pub_sha256"] != sha(key):
        raise ValueError("The record is for another purpose or another Cosign key")
    if record["repositories"] != REPOSITORIES:
        raise ValueError("The record names an unexpected registry")
    digests = [record["index"], *record["platforms"].values()]
    if (
        tuple(sorted(record["platforms"])) != PLATFORMS
        or len(set(digests)) != len(digests)
        or not all(isinstance(d, str) and FIELDS["index"].fullmatch(d) for d in digests)
    ):
        raise ValueError("Invalid or repeated image digests in the release record")
    sources = record["sha256"]
    if set(sources) != {HELPER_SOURCES} or not isinstance(sources[HELPER_SOURCES], str):
        raise ValueError("The record must name helper-sources.zip only")
    if not FIELDS["cosign_pub_sha256"].fullmatch(sources[HELPER_SOURCES]):
        raise ValueError("Invalid helper-sources.zip digest in the release record")


def endorsements(folder, signers, purpose="release"):
    """Check both OpenSSH signatures before either file is read as data."""
    files = {}
    for name in (PUBLIC, RECORD):
        files[name] = (folder / name).read_bytes()
        check_signature(signers, NAMESPACE, files[name], folder / (name + ".sig"))
    record = read_json(files[RECORD])
    check_record(record, files[PUBLIC], purpose)
    return record, files


def check_index(raw, record):
    """The registry's bytes must be the endorsed index and list the endorsed platform images."""
    if "sha256:" + sha(raw) != record["index"]:
        raise ValueError("The registry returned a different image index")
    index = read_json(raw)
    found = {}
    for entry in index["manifests"]:
        platform = entry["platform"]["os"] + "/" + entry["platform"]["architecture"]
        found[platform] = entry["digest"]
    count = len(index["manifests"])
    if index.get("mediaType") != INDEX or count != len(found) or found != record["platforms"]:
        raise ValueError("The image index does not list the endorsed platform images")


def check_statement(bundle, digest, record_hash, purpose="release"):
    """The signed statement must name this index, this record and this purpose, nothing else."""
    envelope = read_json(bundle)["dsseEnvelope"]
    statement = read_json(base64.b64decode(envelope["payload"], validate=True))
    subject = {
        "digest": {"sha256": digest.removeprefix("sha256:")},
        "annotations": {PURPOSE: purpose, RECORD_HASH: record_hash},
    }
    if (
        statement["_type"] != "https://in-toto.io/Statement/v1"
        or statement["predicateType"] != PREDICATE
        or statement["subject"] != [subject]
    ):
        raise ValueError("The signature does not bind this image index to the release record")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    """A read token must never follow a redirect to another host."""

    def redirect_request(self, *args, **kwargs):
        return None


def read_limited(request):
    opener = urllib.request.build_opener(NoRedirect)
    with opener.open(request, timeout=30) as response:
        data = response.read(LIMIT + 1)
    if len(data) > LIMIT:
        raise ValueError("The registry answer is too large to be an image index")
    return data


def fetch_index(registry, digest, endpoints=ENDPOINTS):
    """Read the index by digest with no credentials. A public image needs an anonymous token."""
    base, realm = endpoints[registry]
    name = REPOSITORIES[registry].split("/", 1)[1]
    request = urllib.request.Request(
        f"{base}/v2/{name}/manifests/{digest}", headers={"Accept": INDEX}
    )
    try:
        return read_limited(request)
    except urllib.error.HTTPError as error:
        if error.code != 401:
            raise
        challenge = error.headers.get("WWW-Authenticate", "")
    fields = dict(re.findall(r'(\w+)="([^"]*)"', challenge))
    if not challenge.lower().startswith("bearer ") or fields.pop("realm", None) != realm:
        raise ValueError("Unexpected sign-in request from the registry")
    token = urllib.request.Request(realm + "?" + urllib.parse.urlencode(fields))
    request.add_header("Authorization", "Bearer " + read_json(read_limited(token))["token"])
    return read_limited(request)


def docker_index(registry, digest):
    """Read the same bytes through Docker's own sign-in, for a repository that is not public."""
    reference = f"{REPOSITORIES[registry]}@{digest}"
    command = ["docker", "buildx", "imagetools", "inspect", "--raw", reference]
    return subprocess.check_output(command, timeout=90, stdin=subprocess.DEVNULL)


def isolated(folder):
    """Cosign gets no saved credentials and no way out: the only proxy is a closed local port."""
    env = {key: os.environ[key] for key in ("SystemRoot", "WINDIR") if key in os.environ}
    for key in ("HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP"):
        env[key] = str(folder)
    env.update(DOCKER_CONFIG=str(folder), XDG_CONFIG_HOME=str(folder))
    env.update(HTTPS_PROXY="http://127.0.0.1:1", HTTP_PROXY="http://127.0.0.1:1")
    env["NO_PROXY"] = "127.0.0.1"
    return env


def verify_bundle(cosign, work, raw, key, bundle):
    """Cosign checks the detached signature over these exact index bytes with the endorsed key."""
    contents = {"index.json": raw, PUBLIC: key, BUNDLE: bundle}
    contents["root.json"] = json.dumps(ROOT).encode()
    for name, data in contents.items():
        (work / name).write_bytes(data)
    command = [cosign, "verify-blob-attestation", "--bundle", BUNDLE, "--key", PUBLIC]
    command += ["--trusted-root", "root.json", "--type", PREDICATE]
    # No public log entry or trusted timestamp exists for these signatures: only the key counts.
    command += ["--rekor-threshold=0", "--timestamp-threshold=0", "index.json"]
    result = subprocess.run(
        command, cwd=work, env=isolated(work), input=b"", capture_output=True, timeout=90
    )
    if result.returncode:
        raise ValueError("Cosign rejected the image signature for this index and key")


def verify(folder, signers, registry, cosign, *, read=fetch_index, helper=None, purpose="release"):
    """Return the endorsed record and the immutable reference, or raise before anything is used."""
    record, files = endorsements(folder, signers, purpose)
    raw = read(registry, record["index"])
    check_index(raw, record)
    bundle = (folder / BUNDLE).read_bytes()
    check_statement(bundle, record["index"], sha(files[RECORD]), purpose)
    with tempfile.TemporaryDirectory() as temp:
        verify_bundle(cosign, Path(temp), raw, files[PUBLIC], bundle)
    if helper is not None:
        with helper.open("rb") as stream:
            actual = hashlib.file_digest(stream, "sha256").hexdigest()
        if actual != record["sha256"][HELPER_SOURCES]:
            raise ValueError("helper-sources.zip is not the archive this release names")
    return record, f"{REPOSITORIES[registry]}@{record['index']}"


def main():
    parser = argparse.ArgumentParser(description="Verify a Kit & Bard release image.")
    parser.add_argument("registry", choices=REPOSITORIES)
    parser.add_argument("folder", type=Path, help="the five verification files of one release")
    parser.add_argument("--signers", type=Path, required=True, help="trusted release signers file")
    parser.add_argument("--cosign", default="cosign", help="Cosign 3.1.7 program")
    parser.add_argument("--docker", action="store_true", help="read through Docker's sign-in")
    parser.add_argument("--helper-sources", type=Path, help="also check this helper-sources.zip")
    args = parser.parse_args()
    cosign = shutil.which(args.cosign)
    if cosign is None:
        parser.error("Install Cosign 3.1.7 or name the program with --cosign")
    read = docker_index if args.docker else fetch_index
    try:
        signers = args.signers.resolve(strict=True)
        record, reference = verify(
            args.folder, signers, args.registry, cosign, read=read, helper=args.helper_sources
        )
    except (OSError, ValueError, LookupError, TypeError, subprocess.SubprocessError) as error:
        sys.exit(f"Verification failed. Do not start the image. {error}")
    print(f"Verified Kit & Bard {record['version']} at commit {record['revision']}")
    print("Image", reference)
    for platform, digest in sorted(record["platforms"].items()):
        print(platform, digest)
    print(HELPER_SOURCES, "SHA-256", record["sha256"][HELPER_SOURCES])


if __name__ == "__main__":
    main()
