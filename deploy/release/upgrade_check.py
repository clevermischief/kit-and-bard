"""Start a candidate image on the data folder that the published release wrote.

Usage: python3 -B deploy/release/upgrade_check.py <candidate image> <published image>
           [--platform linux/amd64]

The published release starts once on a new volume, which creates its database and key,
and stops. The candidate then starts on the same volume and must report healthy. This
shows that an upgrade starts. It does not compare the content before and after. Both
containers and the volume are removed at the end. Standard library only.
"""

import argparse
from collections.abc import Callable
import io
import subprocess
import sys
import tarfile
import time
import uuid

# The settings of the published Compose file, without a port: nothing outside needs to connect.
SETTINGS = {
    "DATA_DIR": "/data",
    "APP_MODULES": "players,studio",
    "AUTH_MODE": "admin",
    "PUBLIC_URL": "http://localhost:8080",
}
# Seconds a container may take to report healthy. An emulated platform starts slowly.
WAIT = 90
# Seconds the server gets to close its database, as the published Compose file allows.
GRACE = "20"

Docker = Callable[..., tuple[int, bytes]]


def docker(*args: str) -> tuple[int, bytes]:
    done = subprocess.run(["docker", *args], stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    return done.returncode, done.stdout


def must(run: Docker, *args: str) -> bytes:
    code, output = run(*args)
    if code:
        tail = output.decode("utf-8", "replace").strip()[-600:]
        raise ValueError(f"docker {args[0]} failed with exit {code}: {tail}")
    return output


def written(archive: bytes) -> list[str]:
    """The files in a copy of the data folder."""
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        return sorted(member.name for member in tar if member.isfile())


def serve(
    run: Docker, image: str, volume: str, platform: str, sleep: Callable[[float], None]
) -> list[str]:
    """Run one image on the volume until it reports healthy. Stop it and list its data files."""
    settings = [part for name, value in SETTINGS.items() for part in ("-e", f"{name}={value}")]
    started = must(
        run, "run", "-d", "--platform", platform, "-v", f"{volume}:/data", *settings, image
    )
    container = started.decode().strip().splitlines()[-1]
    try:
        for _ in range(WAIT):
            if run("exec", container, "/kitandbard", "healthcheck")[0] == 0:
                break
            sleep(1)
        else:
            log = run("logs", "--tail", "40", container)[1].decode("utf-8", "replace")
            raise ValueError(f"{image} did not report healthy within {WAIT} seconds\n{log}")
        must(run, "stop", "--time", GRACE, container)
        return written(must(run, "cp", f"{container}:/data", "-"))
    finally:
        run("rm", "-f", container)


def check(
    candidate: str,
    published: str,
    platform: str,
    run: Docker = docker,
    sleep: Callable[[float], None] = time.sleep,
) -> None:
    volume = f"kitandbard-upgrade-{uuid.uuid4().hex[:12]}"
    must(run, "pull", "--platform", platform, published)
    must(run, "volume", "create", volume)
    try:
        before = serve(run, published, volume, platform, sleep)
        if not before:
            # An empty folder would let any candidate pass, as on a first installation.
            raise ValueError(f"{published} wrote no data, so there is nothing to upgrade")
        print(f"{published} wrote {len(before)} files and stopped")
        after = serve(run, candidate, volume, platform, sleep)
        print(f"{candidate} started on that data and reports healthy, with {len(after)} files")
    finally:
        run("volume", "rm", "-f", volume)


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Start a candidate image on the data of the published release."
    )
    parser.add_argument("candidate", help="The image to test, already on this computer")
    parser.add_argument("published", help="The image of the published release, pulled here")
    parser.add_argument("--platform", default="linux/amd64")
    args = parser.parse_args()
    try:
        check(args.candidate, args.published, args.platform)
    except (ValueError, OSError, tarfile.TarError) as error:
        print(f"Upgrade check failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
