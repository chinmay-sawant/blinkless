package layout

import "testing"

func TestBreakAfterClosingStraightQuote(t *testing.T) {
	t.Parallel()

	if endsWithOpenBracket("'a'") || endsWithOpenBracket(`say "go"`) {
		t.Fatal("a quote after a letter closes the word, so a line may break after it")
	}

	for _, s := range []string{"'", `"`, `x "`, "(", "“", "x '"} {
		if !endsWithOpenBracket(s) {
			t.Fatalf("%q ends with an opening mark", s)
		}
	}

	if isAttachPunct("'b'") || !isAttachPunct("'") || !isAttachPunct("',") || isAttachPunct("'\u00ab'") {
		t.Fatal("only a token made of closing marks attaches to the previous word")
	}

	res := layoutHTML(t, `<html><body style="margin:0;font-size:12px"><div style="width:90px">quotes: 'a' 'b' 'c' 'd' 'e' 'f'</div></body></html>`)
	if lines := countTextLines(res); lines < 2 {
		t.Fatalf("quoted words must wrap inside a 90px box, got %d line", lines)
	}
}

func countTextLines(res *Result) int {
	ys := map[int]bool{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			ys[int(op.Y)] = true
		}
	}

	return len(ys)
}
