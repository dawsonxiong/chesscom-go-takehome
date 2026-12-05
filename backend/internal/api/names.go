package api

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxNameLength is in characters, matching VARCHAR(24) in MySQL.
const MaxNameLength = 24

var ErrBadName = errors.New("name must be at most 24 characters, with no control characters")

// cleanName normalises an optional display name: surrounding space trimmed,
// inner runs of whitespace collapsed to one space. Empty means unnamed.
// Names are only ever rendered as text, so this is about tidiness and length,
// not escaping.
func cleanName(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ErrBadName
	}
	for _, r := range raw {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return "", ErrBadName
		}
	}
	name := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", ErrBadName
	}
	return name, nil
}
