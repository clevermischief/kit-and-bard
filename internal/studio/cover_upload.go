package studio

import (
	"context"
	"errors"
	"net/http"

	"kitandbard/internal/yoto"
)

// MaxCoverBytes is the largest cover picture sent to Yoto.
const MaxCoverBytes = 10 << 20

// ErrCoverInvalid is a cover that is empty, too large, or not a PNG or JPEG.
var ErrCoverInvalid = errors.New("cover is not a PNG or JPEG of at most 10 MB")

// CoverUploader sends a cover picture to the account.
type CoverUploader interface {
	UploadCover(ctx context.Context, data []byte, contentType string) (yoto.UploadedCover, error)
}

// uploadCover sends a finished cover to Yoto and answers its address there.
func (s *Service) uploadCover(ctx context.Context, data []byte) (string, error) {
	covers, ok := s.opts.Uploader.(CoverUploader)
	if !ok || s.opts.Uploader == nil {
		return "", ErrIconsUnwritable
	}
	kind := http.DetectContentType(data)
	if len(data) == 0 || len(data) > MaxCoverBytes || (kind != "image/png" && kind != "image/jpeg") {
		return "", ErrCoverInvalid
	}
	up, err := covers.UploadCover(ctx, data, kind)
	if err != nil {
		return "", err
	}
	if yoto.UploadedCoverURL(up.MediaURL) == "" {
		return "", errors.New("yoto answered a cover address outside its cover host")
	}
	return up.MediaURL, nil
}
