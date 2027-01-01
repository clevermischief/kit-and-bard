# Release signing key

Every Kit & Bard release is signed with one release key. This page gives that key's signers file. It is published apart from the releases on GitHub, so a changed release cannot bring its own key with it.

## The signers file

Download [kitandbard_allowed_signers](https://kitandbard.com/release-key/kitandbard_allowed_signers), or write a file of that name yourself. It holds this one line, with a line break at its end:

```text
kitandbard-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPWJ3LVpTzKX7VR29wNYtbYZ7qILd6ljw5QfzKyu4ND6
```

Check the file before you use it:

```sh
sha256sum kitandbard_allowed_signers
ssh-keygen -l -f kitandbard_allowed_signers
```

| Check | Expected |
| :-- | :-- |
| SHA-256 of the file | `35e7b14d1bf342a3d57f4f4e94e04b00e94ca2e3f07e2b48b2801059b7ce3db5` |
| Key fingerprint | `SHA256:0G+thP7lVyAE+dOz/MB6JIMISPiJzq/zGZX2C+XeACw` |

The release notes on GitHub give the same fingerprint. The release tools in the source hold the same SHA-256 and accept no other signers file.

## What the key signs

- The checksum files of the source archive and of `helper-sources.zip`.
- The image signing key, `cosign.pub`, and the release record, `release.json`. Cosign signs the image with that image signing key.

[Install](../../INSTALL.md) gives the commands that check a release with this file. Stop if any of them fails.

## If the key changes

A new key appears here first. A release signed with the current key announces it in its release notes. Do not accept a new key from any other place.

Report a problem with a release or its signatures as the [security policy](../../SECURITY.md) describes.
