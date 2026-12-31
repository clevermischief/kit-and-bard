package builder

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kitandbard/internal/yoto"
)

// keptCoverPrefix marks a draft's cover as one kept on this server: "kept:12".
const keptCoverPrefix = "kept:"

// KeptCover is a draft's cover choice for kept cover id.
func KeptCover(id int64) string { return keptCoverPrefix + strconv.FormatInt(id, 10) }

// KeptCoverID is the kept cover a draft's choice names, if it names one.
func KeptCoverID(cover string) (int64, bool) {
	digits, ok := strings.CutPrefix(cover, keptCoverPrefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	return id, err == nil && id > 0 && KeptCover(id) == cover
}

// MaxTitleCovers is how many connected titles' covers a draft remembers.
const MaxTitleCovers = 30

var titleCoverImage = regexp.MustCompile(`^/api/v1/services/[0-9]{1,18}/items/[A-Za-z0-9._~%-]{1,400}/cover$`)

func validTitleCovers(covers []TitleCover) bool {
	return len(covers) <= MaxTitleCovers && !slices.ContainsFunc(covers, func(c TitleCover) bool {
		return utf8.RuneCountInString(c.Title) > 500 || !titleCoverImage.MatchString(c.Image)
	})
}

// validCover reports whether a draft's cover is one a card can be made with.
func validCover(cover string) bool {
	if _, ok := KeptCoverID(cover); ok {
		return true
	}
	return yoto.ValidDraftCover(cover)
}
