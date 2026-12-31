"""Cosign 3 detached image signatures through an in-memory, read-only loopback endpoint.

Cosign signs an image by its registry address. The endpoint here answers on 127.0.0.1 only,
serves the one index being signed and accepts no write, so signing needs no registry, no
sign-in and no network. Signatures are written to a file. Nothing is uploaded and no
transparency log or timestamp service is contacted.
"""

from contextlib import contextmanager
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
import subprocess
from threading import Thread

from verify_image import INDEX, MANIFEST, PREDICATE, ROOT, isolated

# The official upstream v3.1.7 programs. Recheck the flags, the bundle format and the offline
# behavior before changing a version, and take a new SHA-256 from the upstream checksum file.
BINARIES = {
    "cosign-windows-amd64.exe": "be12bfd0f59136ea1c044edbca976a15b448a931239c58e020edc90dd6721695",
    "cosign-linux-amd64": "51c91de4d1a42872db0067b48518175e8cb08f6c1d53c21bdc8cb1c552f53afe",
}
BUNDLE = "application/vnd.dev.sigstore.bundle.v0.3+json"
REPOSITORY = "kit-and-bard/release"
PREFIX = f"/v2/{REPOSITORY}/"
# A signing configuration that names no certificate authority, log or timestamp service.
CONFIG = {
    "mediaType": "application/vnd.dev.sigstore.signingconfig.v0.2+json",
    "rekorTlogConfig": {},
    "tsaConfig": {},
}
ENCRYPTED = b"-----BEGIN ENCRYPTED SIGSTORE PRIVATE KEY-----"


def descriptor(data, media):
    return {
        "size": len(data),
        "digest": "sha256:" + hashlib.sha256(data).hexdigest(),
        "mediaType": media,
    }


def responses(index, signature):
    """Expose one checked index and, for verification, its detached bundle as an OCI referrer."""
    subject = descriptor(index, INDEX)
    paths = {
        "/v2/": (b"{}", "application/json"),
        PREFIX + "manifests/" + subject["digest"]: (index, INDEX),
    }
    if signature is not None:
        layer = descriptor(signature, BUNDLE)
        annotations = {
            "dev.sigstore.bundle.content": "dsse-envelope",
            "dev.sigstore.bundle.predicateType": PREDICATE,
        }
        referrer = json.dumps(
            {
                "schemaVersion": 2,
                "mediaType": MANIFEST,
                "subject": subject,
                "artifactType": BUNDLE,
                "config": descriptor(b"{}", "application/vnd.oci.empty.v1+json"),
                "layers": [layer],
                "annotations": annotations,
            }
        ).encode()
        item = dict(descriptor(referrer, MANIFEST), artifactType=BUNDLE)
        listing = json.dumps({"schemaVersion": 2, "mediaType": INDEX, "manifests": [item]})
        paths[PREFIX + "referrers/" + subject["digest"]] = (listing.encode(), INDEX)
        paths[PREFIX + "manifests/" + item["digest"]] = (referrer, MANIFEST)
        paths[PREFIX + "blobs/" + layer["digest"]] = (signature, BUNDLE)
    return paths


@contextmanager
def serve(paths):
    """Answer GET and HEAD for these paths on 127.0.0.1 only. Every other request fails."""

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_GET(self):
            if self.path not in paths:
                self.send_error(404)
                return
            body, media = paths[self.path]
            self.send_response(200)
            self.send_header("Content-Type", media)
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Docker-Content-Digest", descriptor(body, media)["digest"])
            self.end_headers()
            if self.command == "GET":
                self.wfile.write(body)

        do_HEAD = do_GET

    with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
        thread = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
        thread.start()
        try:
            yield f"127.0.0.1:{server.server_port}"
        finally:
            server.shutdown()
            thread.join()


@contextmanager
def endpoint(index, signature=None):
    """The address Cosign is given: one index by digest, on this computer only."""
    with serve(responses(index, signature)) as address:
        yield f"{address}/{REPOSITORY}@" + descriptor(index, INDEX)["digest"]


class Cosign:
    def __init__(self, binary, folder):
        name = "cosign-windows-amd64.exe" if os.name == "nt" else "cosign-linux-amd64"
        self.binary = binary.resolve(strict=True)
        with self.binary.open("rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != BINARIES[name]:
                raise ValueError(f"Expected the official Cosign v3.1.7 {name}")
        self.folder = folder
        self.env = isolated(folder)
        (folder / "config.json").write_bytes(json.dumps(CONFIG).encode())
        (folder / "root.json").write_bytes(json.dumps(ROOT).encode())

    def run(self, *args, password=None):
        env = self.env.copy()
        if password is not None:
            # The empty-password check or a random test password only. A real password is
            # typed at Cosign's own hidden prompt and never passes through this program.
            env["COSIGN_PASSWORD"] = password
        quiet = args[0] == "verify" or password is not None
        return subprocess.run(
            [self.binary, *args],
            env=env,
            cwd=self.folder,
            check=True,
            timeout=180,
            stdin=subprocess.DEVNULL if password is not None else None,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE if quiet else None,
        )

    def check_key(self, key, public, password=None):
        """The key must be password protected and must be the one the release key endorsed."""
        if not key.read_bytes().startswith(ENCRYPTED):
            raise ValueError("Expected a password-protected Cosign private key")
        empty = subprocess.run(
            [self.binary, "public-key", "--key", key],
            env=dict(self.env, COSIGN_PASSWORD=""),
            cwd=self.folder,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=30,
        )
        if empty.returncode == 0:
            raise ValueError("Empty Cosign password")
        actual = self.run("public-key", "--key", key, password=password).stdout
        if actual.strip() != public.read_bytes().strip():
            raise ValueError("Private key does not match the endorsed public key")

    def sign(self, index, annotations, key, path, password=None):
        if path.exists() or path.is_symlink():
            raise FileExistsError(path)
        with endpoint(index) as ref:
            options = ["--upload=false", "--bundle", path, "--signing-config", "config.json"]
            options += ["--trusted-root", "root.json", "--yes", *annotations]
            self.run("sign", "--key", key, *options, ref, password=password)

    def verify(self, index, annotations, public, path):
        with endpoint(index, path.read_bytes()) as ref:
            options = ["--trusted-root", "root.json", "--rekor-threshold=0"]
            options += ["--timestamp-threshold=0", *annotations]
            self.run("verify", "--key", public, *options, ref)
