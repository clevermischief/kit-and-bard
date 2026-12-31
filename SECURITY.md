# Security policy

## Report a vulnerability privately

Report security vulnerabilities privately through **Security → Report a vulnerability**
on the official GitHub repository (`https://github.com/clevermischief/kit-and-bard`).
See [GitHub's private reporting instructions](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately).

Keep security details out of public issues, discussions, pull requests, and
translation comments. Do not use a public issue tracker to report an
unpatched vulnerability.

Include the Kit & Bard version (or copy the sanitized **Support summary** from
**Settings → Server**), installation method, affected workspace, and access mode.
Explain the impact, the access needed, and the smallest steps to reproduce
with fictional data on a system you control. If relevant, include a redacted
error code or request ID.

Never send credentials, authorization links, callback addresses, setup codes,
session cookies, API keys, jukebox links, signed media URLs, recordings,
family screenshots, databases, backups, or raw logs. Omit children's details
and player identifiers. Avoid testing on other people's devices.

## Supported versions

Security fixes target the latest published `0.1.x` release line. Report
problems found in older test builds too; a fix may require upgrading to the
latest release.

## Maintaining your installation

Keep no-login instances (`AUTH_MODE=none`) on a trusted private network. Do
not expose them to the internet or port-forward them. Use authenticated access
(`AUTH_MODE=admin`) and HTTPS for remote use. Keep the host and application
updated, restrict access to storage, and keep backups private. Only grant
integrations the access they need.

Installation, access control, backup, and recovery remain with the operator.
