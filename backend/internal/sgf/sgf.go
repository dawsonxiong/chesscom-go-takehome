// Package sgf writes games in Smart Game Format (FF[4]), the file format every
// Go program and server reads: https://www.red-bean.com/sgf/
package sgf

import (
	"fmt"
	"strings"
	"time"

	"gogame/internal/game"
)

// Game is what goes into a record.
type Game struct {
	Size   int
	Komi   float64
	Date   time.Time
	Result string      // "B+R", "W+4.5", "Draw" or "" while in progress
	Moves  []game.Move // the game as it stands (undone moves already removed)
	Black  string      // player names; "" writes "Black" / "White"
	White  string
}

// Encode returns the SGF text. Area scoring with positional superko is closest
// to SGF's "Chinese" ruleset. Resume and resign entries are not moves in SGF:
// play simply continues after passes, and a resignation is in RE.
func Encode(g Game) string {
	var b strings.Builder
	b.WriteString("(;GM[1]FF[4]CA[UTF-8]AP[gogame]RU[Chinese]\n")
	fmt.Fprintf(&b, "SZ[%d]KM[%s]DT[%s]PB[%s]PW[%s]", g.Size, trimFloat(g.Komi), g.Date.UTC().Format("2006-01-02"),
		text(g.Black, "Black"), text(g.White, "White"))
	if r := result(g.Result); r != "" {
		fmt.Fprintf(&b, "RE[%s]", r)
	}
	n := 0
	for _, m := range g.Moves {
		if m.Kind != game.KindPlay && m.Kind != game.KindPass {
			continue
		}
		if n%10 == 0 {
			b.WriteString("\n")
		}
		n++
		fmt.Fprintf(&b, ";%s[%s]", colorTag(m.Color), coord(m))
	}
	b.WriteString(")\n")
	return b.String()
}

// text escapes a SimpleText value: "]" would end it, and backslash escapes.
func text(s, fallback string) string {
	if s == "" {
		s = fallback
	}
	return strings.NewReplacer(`\`, `\\`, "]", `\]`).Replace(s)
}

func colorTag(c game.Color) string {
	if c == game.White {
		return "W"
	}
	return "B"
}

// coord is two letters, column then row from the top-left ("aa"); a pass is
// empty, as FF[4] prefers over the legacy "tt".
func coord(m game.Move) string {
	if m.Kind == game.KindPass {
		return ""
	}
	return string([]byte{byte('a' + m.Point.X), byte('a' + m.Point.Y)})
}

func result(r string) string {
	if r == "Draw" {
		return "0"
	}
	return r
}

func trimFloat(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", f), "0"), ".")
}
