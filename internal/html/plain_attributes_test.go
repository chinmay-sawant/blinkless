package html

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestPlainAttributesMatchStateMachine reads random attribute text with and
// without the short path for name="value" pairs.
func TestPlainAttributesMatchStateMachine(t *testing.T) {
	t.Parallel()

	pieces := []string{
		`class="a b"`, `id="r1"`, `ID="x"`, `data-k=""`, ` `, ` `, "\n", `/`, `>`, `=`, `"`, `'`, `x='y'`, `checked`,
		`href="?a=1&amp;b"`, `v="a>b"`, `n="\x00"`, `n\x00="1"`, `a=b`, `class="again"`, `t="open`, `é="1"`, `w="1"h="2"`,
	}
	rng := rand.New(rand.NewPCG(9, 10)) //nolint:gosec // a fixed seed repeats the same tags.

	for range 200_000 {
		var text strings.Builder

		for range rng.IntN(8) {
			text.WriteString(pieces[rng.IntN(len(pieces))])

			if rng.IntN(2) == 0 {
				text.WriteByte(' ')
			}
		}

		if rng.IntN(4) > 0 {
			text.WriteByte('>')
		}

		src := " " + text.String()
		got, gotClosing, gotNext, gotOK := scanTagAttributesInto(src, 0, nil)
		want, wantClosing, wantNext, wantOK := scanAnyAttributes(src, 0, nil, 0)

		if gotOK != wantOK || gotOK && (!slices.Equal(got, want) || gotClosing != wantClosing || gotNext != wantNext) {
			t.Fatalf("%q\n got %q %v %d %v\nwant %q %v %d %v",
				src, got, gotClosing, gotNext, gotOK, want, wantClosing, wantNext, wantOK)
		}
	}
}
