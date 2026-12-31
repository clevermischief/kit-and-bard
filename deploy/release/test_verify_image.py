"""Offline checks of what a recipient runs, with disposable keys and loopback fixtures only."""

import base64
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import tempfile
from threading import Thread
import unittest
from unittest.mock import patch
import urllib.error

import rehearsal
import verify_image as image

KEY = b"-----BEGIN PUBLIC KEY-----\nYWJj\n-----END PUBLIC KEY-----\n"
NAME = "clevermischief/kit-and-bard"


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def index_bytes(platforms):
    entries = [
        {
            "mediaType": image.MANIFEST,
            "digest": value,
            "size": 3,
            "platform": dict(zip(("os", "architecture"), name.split("/"))),
        }
        for name, value in platforms.items()
    ]
    return json.dumps({"schemaVersion": 2, "mediaType": image.INDEX, "manifests": entries}).encode()


def bundle_bytes(subject, record_hash, purpose):
    statement = {
        "_type": "https://in-toto.io/Statement/v1",
        "predicateType": image.PREDICATE,
        "subject": [
            {
                "digest": {"sha256": subject[7:]},
                "annotations": {image.PURPOSE: purpose, image.RECORD_HASH: record_hash},
            }
        ],
    }
    payload = base64.b64encode(json.dumps(statement).encode()).decode()
    return json.dumps({"dsseEnvelope": {"payload": payload}}).encode()


class RecordTests(unittest.TestCase):
    def setUp(self):
        self.platforms = {"linux/amd64": "sha256:" + "1" * 64, "linux/arm64": "sha256:" + "2" * 64}
        self.index = index_bytes(self.platforms)
        self.record = {
            "version": "0.1.0",
            "revision": "a" * 40,
            "purpose": "release",
            "cosign_pub_sha256": hashlib.sha256(KEY).hexdigest(),
            "repositories": dict(image.REPOSITORIES),
            "index": digest(self.index),
            "platforms": dict(self.platforms),
            "sha256": {"helper-sources.zip": "3" * 64},
        }

    def test_release_identity(self):
        image.check_record(self.record, KEY)
        same = "sha256:" + "1" * 64
        changes = {
            "purpose": "test-only",
            "cosign_pub_sha256": "0" * 64,
            "revision": "a" * 39,
            "version": "v0.1.0",
            "index": "sha256:" + "1" * 63,
            "repositories": dict(image.REPOSITORIES, hub="docker.io/someone/kit-and-bard"),
            "platforms": {"linux/amd64": same},
            "sha256": {"other.zip": "3" * 64},
        }
        for field, value in changes.items():
            with self.subTest(field=field), self.assertRaises(ValueError):
                image.check_record(dict(self.record, **{field: value}), KEY)
        with self.assertRaisesRegex(ValueError, "fields"):
            image.check_record(dict(self.record, extra="1"), KEY)

    def test_each_platform_keeps_its_own_digest(self):
        for platforms in (
            {"linux/amd64": self.platforms["linux/amd64"], "windows/amd64": "sha256:" + "2" * 64},
            dict(self.platforms, **{"linux/arm64": self.platforms["linux/amd64"]}),
            dict(self.platforms, **{"linux/arm64": self.record["index"]}),
            dict(self.platforms, **{"linux/arm64": "2" * 64}),
        ):
            with self.subTest(platforms=platforms), self.assertRaisesRegex(ValueError, "digests"):
                image.check_record(dict(self.record, platforms=platforms), KEY)

    def test_a_rehearsal_record_is_never_a_release(self):
        rehearsal_record = dict(self.record, purpose="test-only")
        image.check_record(rehearsal_record, KEY, "test-only")
        with self.assertRaisesRegex(ValueError, "purpose"):
            image.check_record(rehearsal_record, KEY)
        with self.assertRaisesRegex(ValueError, "purpose"):
            image.check_record(self.record, KEY, "test-only")

    def test_a_field_given_twice_is_refused(self):
        with self.assertRaisesRegex(ValueError, "Duplicate"):
            image.read_json(b'{"index": "one", "index": "two"}')

    def test_index_must_be_the_endorsed_bytes(self):
        image.check_index(self.index, self.record)
        with self.assertRaisesRegex(ValueError, "different image index"):
            image.check_index(self.index + b"\n", self.record)
        exchanged = dict(zip(self.platforms, reversed(self.platforms.values())))
        with self.assertRaisesRegex(ValueError, "endorsed platform"):
            image.check_index(self.index, dict(self.record, platforms=exchanged))
        extra = index_bytes(dict(self.platforms, **{"unknown/unknown": "sha256:" + "4" * 64}))
        with self.assertRaisesRegex(ValueError, "endorsed platform"):
            image.check_index(extra, dict(self.record, index=digest(extra)))
        listed = self.index.replace(b"oci.image.index.v1", b"docker.distribution.manifest.list.v2")
        with self.assertRaisesRegex(ValueError, "endorsed platform"):
            image.check_index(listed, dict(self.record, index=digest(listed)))

    def test_wrong_signature_subject_record_or_purpose(self):
        subject, record_hash = self.record["index"], "5" * 64
        bundle = bundle_bytes(subject, record_hash, "release")
        image.check_statement(bundle, subject, record_hash)
        for wrong in (
            ("sha256:" + "6" * 64, record_hash, "release"),
            (subject, "6" * 64, "release"),
            (subject, record_hash, "test-only"),
        ):
            with self.subTest(wrong=wrong), self.assertRaisesRegex(ValueError, "bind"):
                image.check_statement(bundle, *wrong)
        rehearsed = bundle_bytes(subject, record_hash, "test-only")
        with self.assertRaisesRegex(ValueError, "bind"):
            image.check_statement(rehearsed, subject, record_hash)


class Registry:
    """A loopback stand-in that asks for a read token the way a public registry does."""

    def __init__(self, body, redirect=False):
        self.requests = []
        fixture = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def answer(self, code, body, headers=()):
                self.send_response(code)
                for name, value in headers:
                    self.send_header(name, value)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_GET(self):
                fixture.requests.append((self.path, dict(self.headers)))
                if self.path.startswith("/token?"):
                    self.answer(200, b'{"token": "anon"}')
                elif redirect:
                    self.answer(302, b"", [("Location", fixture.base + "/elsewhere")])
                elif self.headers.get("Authorization") != "Bearer anon":
                    scope = f'service="registry.test",scope="repository:{NAME}:pull"'
                    challenge = f'Bearer realm="{fixture.base}/token",{scope}'
                    self.answer(401, b"", [("WWW-Authenticate", challenge)])
                else:
                    self.answer(200, body)

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.base = f"http://127.0.0.1:{self.server.server_port}"
        self.thread = Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.05})
        self.thread.daemon = True
        self.thread.start()

    def close(self):
        self.server.shutdown()
        self.thread.join()
        self.server.server_close()


class FetchTests(unittest.TestCase):
    def serve(self, body, **options):
        registry = Registry(body, **options)
        self.addCleanup(registry.close)
        return registry, {"ghcr": (registry.base, registry.base + "/token")}

    def test_anonymous_token_flow_returns_the_exact_bytes(self):
        body = index_bytes({"linux/amd64": "sha256:" + "1" * 64})
        registry, endpoints = self.serve(body)
        self.assertEqual(image.fetch_index("ghcr", digest(body), endpoints), body)
        first, token, second = registry.requests
        self.assertEqual(first[0], f"/v2/{NAME}/manifests/{digest(body)}")
        self.assertEqual(first[1]["Accept"], image.INDEX)
        self.assertNotIn("Authorization", first[1])
        self.assertIn("service=registry.test", token[0])
        self.assertIn("scope=repository%3Aclevermischief%2Fkit-and-bard%3Apull", token[0])
        self.assertEqual(second[1]["Authorization"], "Bearer anon")

    def test_token_only_from_the_expected_address(self):
        registry, _ = self.serve(b"{}")
        endpoints = {"ghcr": (registry.base, "https://tokens.example/token")}
        with self.assertRaisesRegex(ValueError, "sign-in"):
            image.fetch_index("ghcr", "sha256:" + "1" * 64, endpoints)
        self.assertEqual(len(registry.requests), 1)

    def test_a_redirect_is_not_followed(self):
        registry, endpoints = self.serve(b"{}", redirect=True)
        with self.assertRaises(urllib.error.HTTPError):
            image.fetch_index("ghcr", "sha256:" + "1" * 64, endpoints)
        self.assertEqual([path for path, _ in registry.requests].count("/elsewhere"), 0)

    def test_an_oversized_answer_is_refused(self):
        _, endpoints = self.serve(b" " * (image.LIMIT + 1))
        with self.assertRaisesRegex(ValueError, "too large"):
            image.fetch_index("ghcr", "sha256:" + "1" * 64, endpoints)

    def test_docker_reads_the_index_by_digest(self):
        wanted = "sha256:" + "1" * 64
        with patch.object(subprocess, "check_output", return_value=b"raw") as run:
            self.assertEqual(image.docker_index("hub", wanted), b"raw")
        command = run.call_args.args[0]
        self.assertEqual(command[:5], ["docker", "buildx", "imagetools", "inspect", "--raw"])
        self.assertEqual(command[5], "docker.io/clevermischief/kit-and-bard@" + wanted)


class VerifyTests(unittest.TestCase):
    """The whole recipient check with a real OpenSSH endorsement and a stand-in for Cosign."""

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.helper = self.root / "helper-sources.zip"
        self.helper.write_bytes(b"synthetic helper sources\n")
        self.key, self.signers = rehearsal.authority(self.root, "release-test")
        self.platforms = {"linux/amd64": "sha256:" + "1" * 64, "linux/arm64": "sha256:" + "2" * 64}
        self.index = index_bytes(self.platforms)
        self.folder = self.endorse("release")

    def endorse(self, purpose, key=None, namespace=image.NAMESPACE):
        folder = Path(tempfile.mkdtemp(dir=self.root))
        record = {
            "version": "0.1.0",
            "revision": "a" * 40,
            "purpose": purpose,
            "cosign_pub_sha256": hashlib.sha256(KEY).hexdigest(),
            "repositories": image.REPOSITORIES,
            "index": digest(self.index),
            "platforms": self.platforms,
            "sha256": {"helper-sources.zip": hashlib.sha256(self.helper.read_bytes()).hexdigest()},
        }
        raw = (json.dumps(record, sort_keys=True, indent=2) + "\n").encode()
        (folder / image.RECORD).write_bytes(raw)
        (folder / image.PUBLIC).write_bytes(KEY)
        bundle = bundle_bytes(record["index"], hashlib.sha256(raw).hexdigest(), purpose)
        (folder / image.BUNDLE).write_bytes(bundle)
        files = (folder / image.PUBLIC, folder / image.RECORD)
        rehearsal.ssh_sign(key or self.key, namespace, *files)
        return folder

    def verify(self, folder, read=None, **options):
        read = read or (lambda registry, wanted: self.index)
        with patch.object(image, "verify_bundle") as cosign:
            try:
                return image.verify(folder, self.signers, "hub", "cosign", read=read, **options)
            finally:
                self.cosign = cosign

    def test_accepts_the_endorsed_image_and_names_it_by_digest(self):
        record, reference = self.verify(self.folder, helper=self.helper)
        self.assertEqual(reference, "docker.io/clevermischief/kit-and-bard@" + digest(self.index))
        self.assertEqual(record["revision"], "a" * 40)
        work, raw, key, bundle = self.cosign.call_args.args[1:]
        self.assertEqual((raw, key), (self.index, KEY))
        self.assertEqual(bundle, (self.folder / image.BUNDLE).read_bytes())

    def test_both_endorsements_are_required(self):
        for name in (image.PUBLIC, image.RECORD):
            folder = self.endorse("release")
            (folder / (name + ".sig")).unlink()
            with self.subTest(missing=name), self.assertRaises((ValueError, OSError)):
                self.verify(folder)
            self.cosign.assert_not_called()

    def test_another_signer_or_another_purpose_is_refused(self):
        stranger, _ = rehearsal.authority(self.root, "stranger-test")
        for folder in (
            self.endorse("release", key=stranger),
            self.endorse("release", namespace="release@kitandbard.com"),
        ):
            with self.assertRaisesRegex(ValueError, "not a cosign@kitandbard.com signature"):
                self.verify(folder)
            self.cosign.assert_not_called()

    def test_a_changed_record_or_key_is_refused(self):
        for name in (image.PUBLIC, image.RECORD):
            folder = self.endorse("release")
            path = folder / name
            path.write_bytes(path.read_bytes() + b" ")
            with self.subTest(changed=name), self.assertRaisesRegex(ValueError, "signature"):
                self.verify(folder)

    def test_a_rehearsal_is_refused_as_a_release(self):
        folder = self.endorse("test-only")
        with self.assertRaisesRegex(ValueError, "purpose"):
            self.verify(folder)
        self.cosign.assert_not_called()
        self.verify(folder, purpose="test-only")

    def test_the_registry_must_return_the_endorsed_index(self):
        asked = []

        def read(registry, wanted):
            asked.append((registry, wanted))
            return self.index + b" "

        with self.assertRaisesRegex(ValueError, "different image index"):
            self.verify(self.folder, read=read)
        self.assertEqual(asked, [("hub", digest(self.index))])
        self.cosign.assert_not_called()

    def test_the_signature_must_name_this_record(self):
        other = self.endorse("release")
        (self.folder / image.BUNDLE).write_bytes(
            bundle_bytes(digest(self.index), "0" * 64, "release")
        )
        with self.assertRaisesRegex(ValueError, "bind"):
            self.verify(self.folder)
        self.cosign.assert_not_called()
        self.verify(other)

    def test_helper_sources_must_be_the_named_archive(self):
        other = self.root / "other.zip"
        other.write_bytes(b"another archive\n")
        with self.assertRaisesRegex(ValueError, "helper-sources.zip"):
            self.verify(self.folder, helper=other)


class CosignCallTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.work = Path(temp.name).resolve()

    def test_isolated_settings(self):
        secrets = {"COSIGN_PASSWORD": "fixture", "AWS_ACCESS_KEY_ID": "fixture"}
        with patch.dict(os.environ, dict(secrets, DOCKER_CONFIG="other")):
            env = image.isolated(self.work)
        self.assertNotIn("COSIGN_PASSWORD", env)
        self.assertNotIn("AWS_ACCESS_KEY_ID", env)
        self.assertEqual(env["DOCKER_CONFIG"], str(self.work))
        self.assertEqual(env["HTTPS_PROXY"], "http://127.0.0.1:1")
        self.assertEqual(env["NO_PROXY"], "127.0.0.1")
        self.assertNotIn("https:", json.dumps(image.ROOT))

    def test_cosign_checks_the_exact_bytes_with_no_log_and_no_network(self):
        with patch.object(subprocess, "run") as run:
            run.return_value.returncode = 0
            image.verify_bundle("cosign", self.work, b"index", KEY, b"bundle")
            command = run.call_args.args[0]
            self.assertEqual(command[:2], ["cosign", "verify-blob-attestation"])
            self.assertEqual(command[command.index("--key") + 1], image.PUBLIC)
            self.assertEqual(command[command.index("--type") + 1], image.PREDICATE)
            self.assertIn("--rekor-threshold=0", command)
            self.assertIn("--timestamp-threshold=0", command)
            self.assertEqual(command[-1], "index.json")
            self.assertEqual(run.call_args.kwargs["env"], image.isolated(self.work))
            self.assertEqual((self.work / "index.json").read_bytes(), b"index")
            self.assertEqual((self.work / image.PUBLIC).read_bytes(), KEY)
            self.assertEqual((self.work / image.BUNDLE).read_bytes(), b"bundle")
            run.return_value.returncode = 1
            with self.assertRaisesRegex(ValueError, "Cosign rejected"):
                image.verify_bundle("cosign", self.work, b"index", KEY, b"bundle")


if __name__ == "__main__":
    unittest.main()
