"""Create, back up, restore or check the OpenSSH release key on a Windows signing computer.

Usage: py -3 -I -B deploy\\release\\release_key.py init
       py -3 -I -B deploy\\release\\release_key.py check
       py -3 -I -B deploy\\release\\release_key.py backup <drive root, for example E:\\>
       py -3 -I -B deploy\\release\\release_key.py restore <drive root> <SHA256 fingerprint>

The key lives in a folder only the current Windows user can open. It signs nothing here
except a random challenge, under a purpose no release accepts. This tool never signs a
release, never publishes and never loads the key into an agent. The passphrase is typed
at OpenSSH's own hidden prompt and nowhere else.
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile

SYSTEM = Path(os.environ.get("SystemRoot", r"C:\Windows")) / "System32"
SSH = SYSTEM / "OpenSSH" / "ssh-keygen.exe"
FOLDER = "KitAndBardReleaseSigning"
BACKUP = "KitAndBardReleaseBackup"
KEY = "kitandbard_release"
PUBLIC = KEY + ".pub"
SIGNERS = "kitandbard_allowed_signers"
SIGNER = "kitandbard-release"
# A recovery check signs under its own purpose, so its signature can never approve a release.
RECOVERY = "recovery@kitandbard.com"


def restrict(folder: Path) -> None:
    """Create a folder that only the current Windows user can open."""
    folder.mkdir()
    identity = subprocess.check_output([SYSTEM / "whoami.exe", "/user", "/fo", "csv", "/nh"])
    sid = identity.strip().split(b",")[-1].strip(b'"').decode("ascii")
    if not sid.startswith("S-1-"):
        raise ValueError("Cannot identify the Windows user")
    grant = ["/inheritance:r", "/grant:r", f"*{sid}:(OI)(CI)F"]
    subprocess.run([SYSTEM / "icacls.exe", folder, *grant], stdout=subprocess.DEVNULL, check=True)


def require_encryption(key: Path) -> None:
    """An empty passphrase must fail. The signing challenge proves the key is usable."""
    command = [SSH, "-y", "-P", "", "-f", key]
    if subprocess.run(command, capture_output=True, stdin=subprocess.DEVNULL).returncode == 0:
        raise ValueError("Refusing an unencrypted signing key. Choose a nonempty passphrase.")


def fingerprint(folder: Path) -> str:
    fields = (folder / PUBLIC).read_bytes().split()
    if not fields or fields[0] != b"ssh-ed25519":
        raise ValueError("Expected the dedicated Ed25519 public key")
    line = subprocess.check_output([SSH, "-E", "sha256", "-lf", folder / PUBLIC])
    return line.split()[1].decode("ascii")


def prove(folder: Path) -> None:
    """Sign a fresh random challenge and verify it against the trusted signers file."""
    with tempfile.TemporaryDirectory(dir=folder) as temp:
        probe = Path(temp) / "challenge"
        data = secrets.token_bytes(32)
        probe.write_bytes(data)
        subprocess.run([SSH, "-Y", "sign", "-f", folder / KEY, "-n", RECOVERY, probe], check=True)
        command = [SSH, "-Y", "verify", "-I", SIGNER, "-f", folder / SIGNERS, "-n", RECOVERY]
        subprocess.run([*command, "-s", probe.with_suffix(".sig")], input=data, check=True)


def validate(folder: Path, expected: str) -> None:
    if fingerprint(folder) != expected:
        raise ValueError("Public fingerprint differs from the independent record")
    require_encryption(folder / KEY)
    fields = (folder / PUBLIC).read_bytes().split()
    signers = SIGNER.encode() + b" " + b" ".join(fields[:2]) + b"\n"
    if (folder / SIGNERS).exists():
        if (folder / SIGNERS).read_bytes() != signers:
            raise ValueError("Unexpected allowed signers file")
    else:
        with (folder / SIGNERS).open("xb") as file:
            file.write(signers)
    prove(folder)


def initialize(folder: Path) -> None:
    """Create the key in a staging folder and activate it only after it proved itself."""
    if folder.exists():
        raise FileExistsError("Signing directory exists. Use check instead.")
    with tempfile.TemporaryDirectory(dir=folder.parent) as temp:
        stage = Path(temp) / "new"
        restrict(stage)
        print("Use a unique passphrase. Confirm it again for the recovery test.")
        command = [SSH, "-t", "ed25519", "-a", "100", "-C", SIGNER, "-f", stage / KEY]
        subprocess.run(command, check=True)
        validate(stage, fingerprint(stage))
        stage.rename(folder)


def copy_pair(source: Path, target: Path) -> None:
    for name in (PUBLIC, KEY):
        if (source / name).resolve(strict=True) != source.resolve() / name:
            raise ValueError("Unexpected link in key directory")
        with (source / name).open("rb") as src, (target / name).open("xb") as dst:
            shutil.copyfileobj(src, dst)


def restore(backup: Path, folder: Path, expected: str) -> None:
    """Copy a backup into an unused folder and keep it only if the recorded key proves itself."""
    if folder.exists():
        raise FileExistsError("Restore requires an unused destination")
    if fingerprint(backup) != expected:
        raise ValueError("Wrong backup fingerprint")
    with tempfile.TemporaryDirectory(dir=folder.parent) as temp:
        stage = Path(temp) / "recovered"
        restrict(stage)
        copy_pair(backup, stage)
        validate(stage, expected)
        stage.rename(folder)


def archive(folder: Path, backup: Path) -> None:
    """Copy the encrypted key to a new backup folder, then restore it somewhere else as a test."""
    expected = fingerprint(folder)
    require_encryption(folder / KEY)
    backup.mkdir()
    copy_pair(folder, backup)
    with tempfile.TemporaryDirectory(dir=folder.parent) as temp:
        restore(backup, Path(temp) / "check", expected)
    print("Encrypted backup restored and tested. Disconnect the backup device.")


def main() -> None:
    parser = argparse.ArgumentParser(description="Manage the Kit & Bard release signing key.")
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("init")
    commands.add_parser("check")
    for action in ("backup", "restore"):
        command = commands.add_parser(action)
        command.add_argument("drive", type=Path, help="root of a separate offline drive")
        if action == "restore":
            command.add_argument("fingerprint", help="previously recorded SHA256 fingerprint")
    args = parser.parse_args()
    if os.name != "nt" or not SSH.is_file() or not sys.stdin.isatty():
        parser.error("Use an interactive Windows terminal with OpenSSH Client installed")
    # The passphrase comes from the keyboard only: no agent and no helper program may supply it.
    for var in ("SSH_AUTH_SOCK", "SSH_ASKPASS", "SSH_ASKPASS_REQUIRE", "DISPLAY"):
        os.environ.pop(var, None)
    folder = Path(os.environ["LOCALAPPDATA"]).resolve() / FOLDER
    if folder.is_symlink() or folder.resolve() != folder:
        parser.error("Unexpected signing directory link")
    if args.action == "init":
        initialize(folder)
    elif args.action == "check":
        validate(folder, fingerprint(folder))
    else:
        drive = args.drive.resolve(strict=True)
        unsuitable = drive.drive == folder.drive or drive.drive.startswith("\\")
        if drive != Path(drive.anchor) or unsuitable:
            parser.error("Choose the root of a different local drive, for example E:\\")
        if args.action == "backup":
            archive(folder, drive / BACKUP)
        else:
            restore(drive / BACKUP, folder, args.fingerprint)
    print("Verified fingerprint", fingerprint(folder))
    print("Trusted signers file", folder / SIGNERS)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"Operation stopped. {error}")
