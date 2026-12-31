package backup

// restoreNote is RESTORE.txt, beside the data folder in every archive. It is plain text so
// it reads the same in any unzip tool.
func restoreNote(encrypted, originals bool) string {
	files := `This backup excludes Studio files because Studio or its file storage was disabled.
If you kept earlier files separately, restore that folder before turning storage back on.`
	if originals {
		files = `Saved Studio originals are under studio-media when present. If you use STUDIO_MEDIA_DIR,
put the contents of studio-media in a fresh folder at that location before starting.
Keep the previous folder until you have opened a draft, an original and an editable cover.`
	}
	what := `This is a plain backup. It does not include the master key, your Yoto sign-in, your
alert channels' addresses and tokens or your connected services' addresses and keys. After
restoring, sign in to Yoto again in Settings, enter each alert channel's address (and token)
again, remove each connected service and connect it again, and turn phone notifications on
again on each phone or browser that had them. Leave the file
restored-from-plain-backup in the data folder so Kit & Bard can create a new master key.
Existing API keys can still work. Rotate any link you need to display again.`
	if encrypted {
		what = `This is an encrypted backup. It includes the master key, your alert channels and your
connected services, but not your Yoto sign-in. After restoring, sign in to Yoto again in Settings. master.key belongs at
the path set by MASTER_KEY_FILE (by default master.key in the data folder, where it already is).`
	}
	return `Kit & Bard backup
=================

` + what + `

` + files + `

Review API keys and Jukebox links before reconnecting clients. Restoring an older copy
can restore access for a key you revoked later. Rotate or delete those keys first.

To restore:
1. Stop Kit & Bard.
2. Move the current data folder aside (do not delete it until the restore works).
3. Extract the kit-and-bard-data folder from this archive and use it as the data folder.
4. Linux and Docker: make it private to the user Kit & Bard runs as, for example
   chown -R <user>:<group> data && chmod -R go-rwx data
5. Start Kit & Bard and check Settings and the Status page.

Browser sessions are excluded. Sign in again if administrator login is on.
`
}
