package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/audiocut"
	"kitandbard/internal/media"
	"kitandbard/internal/storage"
	"kitandbard/internal/streams"
	"kitandbard/internal/studio"
	"kitandbard/internal/vault"
	"kitandbard/internal/webfile"
	"kitandbard/internal/yoto"
)

// newBuilder builds the MYO builder on the Studio store and the Studio grant.
// Without a Studio grant there is nothing to upload with, and the routes answer
// builder_unavailable.
// builderDeps are what the MYO builder is made from.
type builderDeps struct {
	syncLibrary    func(context.Context, []string) error
	store, library *storage.Store // studio.db, and the shared library for its icons
	grant          *vault.Vault
	controls       *yoto.Controls
	images         *artwork.Cache
	logger         *slog.Logger
	// files, spoolDir, spoolLimit and ffmpeg let the builder copy a connected title's audio
	//; nil files leave copying unavailable, nil ffmpeg copies only MP3
	// originals that fit a track.
	files      studio.FileSource
	spoolDir   string
	spoolLimit int64
	ffmpeg     *audiocut.FFmpeg
	// kept lets the builder make pieces from a file kept in Studio files; it needs
	// the spool folder and ffmpeg too.
	kept studio.KeptSource
	// keeper and web let the builder fetch a file from a web address into Studio files
	//; nil leaves that unavailable.
	keeper studio.FileKeeper
	web    studio.WebFiles
}

func newBuilder(d builderDeps) (*studio.Service, error) {
	store, library, grant, controls, images, logger := d.store, d.library, d.grant, d.controls, d.images, d.logger
	if store == nil || grant == nil {
		return nil, nil
	}
	api, err := controls.API("studio", yoto.APIBase)
	if err != nil {
		return nil, err
	}
	// Its own stream checker: Studio-only installs have no Players library to share one with.
	checker := streams.New(streams.Options{Client: streams.NewImportClient(), Now: time.Now})
	y := studioYoto{grant: grant, api: api}
	opts := studio.Options{SyncLibrary: d.syncLibrary, Store: store, Yoto: y, Streams: checker, Playable: y, Writer: y, Icons: y, Uploader: y, Images: iconImages{images},
		Library: libraryIconStore(library), WebIcons: checker, Pictures: checker, Now: time.Now, Logger: logger}
	if d.files != nil {
		opts.Files, opts.Putter, opts.SpoolDir, opts.SpoolLimit, opts.FFmpeg = d.files, audioPutter{yoto.NewUploadHTTPClient()}, d.spoolDir, d.spoolLimit, d.ffmpeg
		opts.Kept = d.kept
	}
	opts.Keeper, opts.Web = d.keeper, d.web
	return studio.New(opts)
}

// audioPutter sends a copied piece to its Yoto upload slot from this server, with the
// client made for presigned uploads. The slot's address carries its own authorisation.
type audioPutter struct{ client *http.Client }

func (p audioPutter) PutAudio(ctx context.Context, slot yoto.UploadSlot, f yoto.AudioFile) error {
	return yoto.UploadAudio(ctx, p.client, slot, f)
}

// keptAudio reads audio kept in Studio files for the builder: where a file lies, so
// FFmpeg reads it in place.
type keptAudio struct{ files *media.Service }

func (k keptAudio) KeptAudio(ctx context.Context, id int64) (studio.KeptAudio, error) {
	file, it, err := k.files.Open(ctx, id)
	if err != nil {
		return studio.KeptAudio{}, errors.Join(studio.ErrKeptGone, err)
	}
	path := file.Name()
	_ = file.Close()
	if it.Kind != media.KindAudio {
		return studio.KeptAudio{}, studio.ErrKeptGone
	}
	return studio.KeptAudio{Path: path, Name: it.Name, ContentType: it.ContentType, Bytes: it.Bytes, SHA256: it.SHA256}, nil
}

// KeepAudio keeps a fetched file in Studio files and answers its id there.
func (k keptAudio) KeepAudio(ctx context.Context, name, contentType string, r io.Reader) (int64, error) {
	it, err := k.files.Save(ctx, media.KindAudio, name, contentType, r)
	switch {
	case errors.Is(err, media.ErrDisabled):
		return 0, studio.ErrKeepOff
	case errors.Is(err, media.ErrFull):
		return 0, studio.ErrKeepFull
	case err != nil:
		return 0, err
	}
	return it.ID, nil
}

// webFiles fetches the one file a parent named by its web address, through the
// client that checks every connection after DNS and never calls this server itself.
type webFiles struct{ opts webfile.Options }

// newWebFiles fetches files of up to what Studio files keeps of audio. Home-network
// addresses are allowed, as for a stream check on a self-hosted install.
func newWebFiles() webFiles {
	return webFiles{webfile.Options{Client: streams.NewImportClient(), MaxBytes: media.MaxAudioBytes, Stall: 45 * time.Second}}
}

func (f webFiles) Valid(address string) bool {
	_, err := webfile.Parse(address, webfile.Address)
	return err == nil
}

func (f webFiles) Open(ctx context.Context, address string) (*webfile.File, error) {
	return webfile.Open(ctx, f.opts, address)
}

// Keeping reports whether Studio files keeps new files now.
func (k keptAudio) Keeping(ctx context.Context) bool {
	set, err := k.files.Settings(ctx)
	return err == nil && set.Enabled
}

// iconImages reads icon images through the shared artwork cache, so the picker's
// images are already there when a parent opens it.
type iconImages struct{ cache *artwork.Cache }

// KeepIcon marks an icon's image so the cache never removes it.
func (i iconImages) KeepIcon(ctx context.Context, ref string) error {
	_, err := i.cache.Keep(ctx, yoto.IconImageURL(ref), "")
	return err
}

func (i iconImages) IconImage(ctx context.Context, ref string) ([]byte, error) {
	local, err := i.cache.Keep(ctx, yoto.IconImageURL(ref), "")
	if err != nil {
		return nil, errors.New("icon image: not an icon reference")
	}
	data, _, err := i.cache.Read(ctx, strings.TrimPrefix(local, "/api/v1/artwork/"))
	return data, err
}

// studioYoto calls Yoto with the Studio grant's access token.
type studioYoto struct {
	grant *vault.Vault
	api   yoto.API
}

func (y studioYoto) UploadSlot(ctx context.Context) (slot yoto.UploadSlot, err error) {
	err = y.access(ctx, func(token string) error { slot, err = y.api.AudioUploadSlot(ctx, token); return err })
	return slot, err
}

func (y studioYoto) Transcoded(ctx context.Context, uploadID string, loudnorm bool) (tc yoto.Transcode, ready bool, err error) {
	err = y.access(ctx, func(token string) error {
		tc, ready, err = y.api.Transcoded(ctx, token, uploadID, loudnorm)
		return err
	})
	return tc, ready, err
}

func (y studioYoto) CreateCard(ctx context.Context, card yoto.Card) (id string, err error) {
	err = y.access(ctx, func(token string) error { id, err = y.api.CreateCard(ctx, token, card); return err })
	return id, err
}

func (y studioYoto) PublicIcons(ctx context.Context) (list []yoto.PublicIcon, err error) {
	err = y.access(ctx, func(token string) error { list, err = y.api.PublicIcons(ctx, token); return err })
	return list, err
}

func (y studioYoto) UserIcons(ctx context.Context) (list []yoto.UserIcon, err error) {
	err = y.access(ctx, func(token string) error { list, err = y.api.UserIcons(ctx, token); return err })
	return list, err
}

// UploadIcon uploads a Pixel Lab icon as sent: autoConvert would resize and darken it.
// UploadCover sends a cover picture with the Studio grant.
func (y studioYoto) UploadCover(ctx context.Context, data []byte, contentType string) (cover yoto.UploadedCover, err error) {
	err = y.access(ctx, func(token string) error {
		cover, err = y.api.UploadCover(ctx, token, data, contentType)
		return err
	})
	return cover, err
}

func (y studioYoto) UploadIcon(ctx context.Context, data []byte, contentType string) (icon yoto.UploadedIcon, err error) {
	err = y.access(ctx, func(token string) error {
		icon, err = y.api.UploadIcon(ctx, token, data, contentType, false)
		return err
	})
	return icon, err
}

func (y studioYoto) OwnCards(ctx context.Context) (cards []yoto.OwnCard, err error) {
	err = y.access(ctx, func(token string) error { cards, err = y.api.OwnCards(ctx, token); return err })
	return cards, err
}

func (y studioYoto) OwnCardContent(ctx context.Context, id string) (body yoto.OwnCardBody, err error) {
	err = y.access(ctx, func(token string) error { body, err = y.api.OwnCardContent(ctx, token, id); return err })
	return body, err
}

func (y studioYoto) PlayableTracks(ctx context.Context, id string) (urls map[[2]string]string, err error) {
	err = y.access(ctx, func(token string) error { urls, err = y.api.PlayableTracks(ctx, token, id); return err })
	return urls, err
}

func (y studioYoto) SaveCardBody(ctx context.Context, body []byte) (id string, err error) {
	err = y.access(ctx, func(token string) error { id, err = y.api.SaveCardBody(ctx, token, body); return err })
	return id, err
}

// access runs one call with a fresh token and drops the token Yoto refuses, so the next
// call refreshes it or asks for sign-in again.
func (y studioYoto) access(ctx context.Context, call func(token string) error) error {
	authorization := y.grant.AuthorizationVersion()
	token, err := y.grant.Access(ctx, time.Now())
	if err != nil {
		return err
	}
	err = call(token.AccessToken)
	if errors.Is(err, yoto.ErrSignInRequired) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return errors.Join(err, y.grant.RejectAccess(cleanup, token.AccessToken, authorization))
	}
	return err
}

// libraryIconStore is the shared library's icon reader, or none without a library store
// (a nil *storage.Store must not become a non-nil interface).
func libraryIconStore(library *storage.Store) studio.LibraryIcons {
	if library == nil {
		return nil
	}
	return library
}
