package sgf

import (
	"strings"
	"testing"
	"time"

	"gogame/internal/game"
)

func TestEncode(t *testing.T) {
	moves := []game.Move{
		{Color: game.Black, Kind: game.KindPlay, Point: game.Point{X: 2, Y: 3}},
		{Color: game.White, Kind: game.KindPass},
		{Color: game.Black, Kind: game.KindPass},
		{Color: game.White, Kind: game.KindResume}, // not an SGF move
		{Color: game.White, Kind: game.KindPlay, Point: game.Point{X: 8, Y: 0}},
		{Color: game.Black, Kind: game.KindResign}, // in RE instead
	}
	got := Encode(Game{
		Size: 9, Komi: 7.5, Result: "W+R", Moves: moves,
		Date: time.Date(2026, 12, 5, 23, 0, 0, 0, time.FixedZone("x", -3*3600)),
	})
	want := "(;GM[1]FF[4]CA[UTF-8]AP[gogame]RU[Chinese]\n" +
		"SZ[9]KM[7.5]DT[2026-12-06]PB[Black]PW[White]RE[W+R]\n" +
		";B[cd];W[];B[];W[ia])\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEncodeInProgressAndDraw(t *testing.T) {
	inProgress := Encode(Game{Size: 19, Komi: 7})
	if strings.Contains(inProgress, "RE[") || !strings.Contains(inProgress, "KM[7]") {
		t.Fatalf("in-progress record: %s", inProgress)
	}
	if draw := Encode(Game{Size: 9, Komi: 7, Result: "Draw"}); !strings.Contains(draw, "RE[0]") {
		t.Fatalf("a draw is RE[0]: %s", draw)
	}
}

func TestEncodeNamesAreEscaped(t *testing.T) {
	got := Encode(Game{Size: 9, Komi: 7.5, Black: `Ada [the] \ best`, White: "Lee"})
	if !strings.Contains(got, `PB[Ada [the\] \\ best]PW[Lee]`) {
		t.Fatalf("names: %s", got)
	}
}
