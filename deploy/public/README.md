# Docker Compose

For a fresh installation, follow [Install Kit & Bard](../../INSTALL.md). Copy [compose.yaml](compose.yaml) and [.env.example](.env.example) into a dedicated folder. Rename the example to `.env` and set the image reference before starting.

## Access and storage

Keep the default `KB_AUTH_MODE=admin`. The legacy value `local` also selects administrator login. For a trusted private network only, `KB_AUTH_MODE=none` deliberately lets everyone who can reach the dashboard administer it. Never publish or forward a no-login service to the internet. A restricted Jukebox link cannot lock down the dashboard. These settings apply to this example only.

The named volume `household` holds the data and master key. Keep it private. Stopping or restarting the service preserves it. Removing the volume destroys the data. Before upgrading, make a Settings backup and a separate stopped copy of the complete volume. Test the backup in isolation and retain the prior image and volume until the new version is verified.

Read `RESTORE.txt` before restoring. Both archive formats require fresh browser and provider sign-ins. Older backups can restore revoked key permissions. Review API keys before reconnecting devices. A plain ZIP leaves out the master key and credentials for alerts and connected services. Existing integrations may still authenticate by key. Rotate keys to display their links again. Encrypted 7z includes the master key. Keep the archive password separately.

When Studio file storage is enabled, archives include saved originals. If the installation disables storage, back up any earlier files separately. With a custom `STUDIO_MEDIA_DIR`, restore the contents of `studio-media` there before starting. Check a recording, picture, edited cover and linked draft. A Settings backup cannot recover a file the server never kept.

If you used an earlier development build on a shared browser, clear the browser’s cached images and files once. Earlier builds allowed it to keep copies of Studio media and covers for up to a year. Avoid deleting site data if you have unsaved browser work.

See [operations and recovery](../../docs/public/operations.md) for administrator password recovery, backup formats, and rollback.
