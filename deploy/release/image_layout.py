"""Read a local OCI image layout and check every byte a release record will name.

A release image is one index with exactly two platform images, linux/amd64 and linux/arm64.
Build it without provenance or SBOM attestations: they add index entries nobody reviewed.
Standard library only, Python 3.11 or newer.
"""

from dataclasses import dataclass
import hashlib
from pathlib import Path
import re
import tarfile

from verify_image import HELPER_SOURCES, INDEX, MANIFEST, PLATFORMS, read_json

VERSION_LABEL = "org.opencontainers.image.version"
# The file inside each image that holds the SHA-256 of the matching helper-sources.zip.
HELPER_PATH = "usr/local/share/helpers/sources.sha256"
HELPER_LINE = re.compile(rb"([0-9a-f]{64})  " + re.escape(HELPER_SOURCES).encode() + rb"\n")
LAYERS = {
    "application/vnd.oci.image.layer.v1.tar": "r|",
    "application/vnd.oci.image.layer.v1.tar+gzip": "r|gz",
}
DIGEST = re.compile("sha256:[0-9a-f]{64}")


@dataclass(frozen=True)
class Layout:
    index: bytes  # the exact bytes both registries must hold
    digest: str
    platforms: dict[str, str]
    version: str
    helper_sha256: str


def blob(layout: Path, descriptor: dict) -> Path:
    """Return a blob only when its size and SHA-256 equal the descriptor that points at it."""
    digest = descriptor["digest"]
    if not DIGEST.fullmatch(digest):
        raise ValueError(f"Unsupported digest {digest}")
    path = layout / "blobs" / "sha256" / digest[7:]
    if path.is_symlink() or not path.is_file() or path.stat().st_size != descriptor["size"]:
        raise ValueError(f"Missing or resized blob {digest}")
    with path.open("rb") as stream:
        if hashlib.file_digest(stream, "sha256").hexdigest() != digest[7:]:
            raise ValueError(f"Changed blob {digest}")
    return path


def image_file(layout: Path, manifest: dict, name: str) -> bytes | None:
    """Read one file from an image. A later layer replaces an earlier one, as in a container."""
    found = None
    for layer in manifest["layers"]:
        mode = LAYERS.get(layer["mediaType"])
        if mode is None:
            raise ValueError(f"Unsupported layer type {layer['mediaType']}")
        with tarfile.open(blob(layout, layer), mode) as archive:
            for entry in archive:
                if entry.name.removeprefix("./").lstrip("/") != name:
                    continue
                stream = archive.extractfile(entry) if entry.isfile() else None
                if stream is None:
                    raise ValueError(f"{name} is not a regular file in the image")
                found = stream.read()
    return found


def platform_image(layout: Path, entry: dict) -> tuple[str, str, str]:
    """Check one platform image and return its platform, version label and helper digest."""
    platform = entry["platform"]["os"] + "/" + entry["platform"]["architecture"]
    if entry["mediaType"] != MANIFEST or platform not in PLATFORMS:
        hint = "Build without provenance or SBOM attestations."
        raise ValueError(f"Unexpected index entry for {platform}. {hint}")
    manifest = read_json(blob(layout, entry).read_bytes())
    config = read_json(blob(layout, manifest["config"]).read_bytes())
    if config["os"] + "/" + config["architecture"] != platform:
        raise ValueError(f"The {platform} entry points at an image for another platform")
    line = image_file(layout, manifest, HELPER_PATH)
    match = HELPER_LINE.fullmatch(line or b"")
    if match is None:
        raise ValueError(f"The {platform} image does not record the helper source digest")
    return platform, config["config"]["Labels"][VERSION_LABEL], match[1].decode()


def inspect(layout: Path) -> Layout:
    """Check all referenced bytes. Nothing here trusts a file name, a tag or a receipt."""
    top = read_json((layout / "index.json").read_bytes())["manifests"]
    if len(top) != 1 or top[0]["mediaType"] != INDEX:
        raise ValueError("Expected one multi-platform image index in the layout")
    raw = blob(layout, top[0]).read_bytes()
    index = read_json(raw)
    platforms, versions, helpers = {}, set(), set()
    for entry in index["manifests"]:
        platform, version, helper = platform_image(layout, entry)
        if platform in platforms:
            raise ValueError(f"The index lists {platform} twice")
        platforms[platform] = entry["digest"]
        versions.add(version)
        helpers.add(helper)
    if index.get("mediaType") != INDEX or tuple(sorted(platforms)) != PLATFORMS:
        raise ValueError("The index must hold linux/amd64 and linux/arm64, nothing else")
    if len(versions) != 1 or len(helpers) != 1:
        raise ValueError("The two platform images differ in version or helper source digest")
    return Layout(raw, top[0]["digest"], platforms, versions.pop(), helpers.pop())
