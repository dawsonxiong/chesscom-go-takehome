package api

import (
	"errors"
	"testing"

	"gogame/internal/game"
)

func TestChooseColor(t *testing.T) {
	heads := func() (bool, error) { return true, nil }
	tails := func() (bool, error) { return false, nil }
	tests := []struct {
		choice string
		flip   func() (bool, error)
		want   game.Color
		err    error
	}{
		{"", heads, game.Black, nil}, // default keeps the old behaviour
		{"black", heads, game.Black, nil},
		{"white", tails, game.White, nil},
		{"random", heads, game.White, nil},
		{"random", tails, game.Black, nil},
		{"purple", heads, game.Empty, ErrBadColor},
		{"Black", heads, game.Empty, ErrBadColor},
	}
	for _, tt := range tests {
		got, err := chooseColor(tt.choice, tt.flip)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("chooseColor(%q) = %v, %v; want %v, %v", tt.choice, got, err, tt.want, tt.err)
		}
	}
}

func TestCoinFlipLandsBothWays(t *testing.T) {
	seen := map[bool]bool{}
	for i := 0; i < 200 && len(seen) < 2; i++ {
		h, err := coinFlip()
		if err != nil {
			t.Fatal(err)
		}
		seen[h] = true
	}
	if len(seen) != 2 {
		t.Fatal("200 flips all landed the same way")
	}
}
