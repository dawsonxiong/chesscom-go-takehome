package api

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	tests := []struct {
		in, want string
		err      error
	}{
		{"", "", nil},
		{"   ", "", nil},
		{"  Ada  Lovelace ", "Ada Lovelace", nil},
		{"Ada\tLovelace\n", "Ada Lovelace", nil}, // whitespace is collapsed, not rejected
		{"李世乭", "李世乭", nil},
		{strings.Repeat("é", 24), strings.Repeat("é", 24), nil}, // characters, not bytes
		{strings.Repeat("a", 25), "", ErrBadName},
		{"bell\a", "", ErrBadName},
		{"rtl‮override", "", ErrBadName}, // format characters can spoof text direction
		{"bad\xffutf8", "", ErrBadName},
	}
	for _, tt := range tests {
		got, err := cleanName(tt.in)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("cleanName(%q) = %q, %v; want %q, %v", tt.in, got, err, tt.want, tt.err)
		}
	}
}
