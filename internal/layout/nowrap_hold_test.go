package layout

import "testing"

// TestNowrapKeepsBoxesOnOneLine: in a nowrap element, an inline-block or image
// stays on the line of what is next to it, even past the edge.
func TestNowrapKeepsBoxesOnOneLine(t *testing.T) {
	t.Parallel()

	const item = `<b class="b"></b>`

	for _, tc := range []struct {
		name, html, css string
		lines           int // how many lines the boxes are on
	}{
		{"boxes", item + item + item, `div { white-space: nowrap; }`, 1},
		{"boxes with spaces", item + ` ` + item + ` ` + item, `div { white-space: nowrap; }`, 1},
		{"pre", item + item + item, `div { white-space: pre; }`, 1},
		{"box and text", item + `some words that are long` + item, `div { white-space: nowrap; }`, 1},
		{"boxes that wrap inside", item + item + item, `div { white-space: nowrap; } b { white-space: normal; }`, 1},
		{"boxes in spans", `<span>` + item + `</span><span>` + item + `</span>` + item, `div { white-space: nowrap; }`, 1},
		{"span", `<span>` + item + item + item + `</span>`, `span { white-space: nowrap; }`, 1},
		{"line break", item + `<br>` + item, `div { white-space: nowrap; }`, 2},
		{"normal", item + item + item, ``, 3},
		{"normal in nowrap", `<span>` + item + item + item + `</span>`, `div { white-space: nowrap; } span { white-space: normal; }`, 3},
		{"nowrap boxes in normal", item + item, `b { white-space: nowrap; }`, 2},
		{"two spans", `<span>` + item + item + `</span> <span>` + item + item + `</span>`, `span { white-space: nowrap; }`, 2},
		{"span after text", `word <span>` + item + item + `</span>`, `span { white-space: nowrap; }`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div>`+tc.html+`</div></body></html>`,
				sheet(t, `body { margin: 0; } div { width: 100px; } .b { display: inline-block; width: 60px; height: 10px; } `+tc.css))

			lines := map[float64]bool{}

			var walk func(b *box)
			walk = func(b *box) {
				if b.node != nil && b.node.Name == "b" {
					lines[b.y] = true
				}

				for _, kid := range b.children {
					walk(kid)
				}
			}
			walk(res.root)

			if len(lines) != tc.lines {
				t.Errorf("boxes on %d lines, want %d: %v", len(lines), tc.lines, lines)
			}
		})
	}
}

// TestNowrapGroupMovesWhole: a nowrap element that does not fit after a word
// goes to the next line in one piece.
func TestNowrapGroupMovesWhole(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div>word <span><b></b>label</span></div></body></html>`,
		sheet(t, `body { margin: 0; font: 16px serif; } div { width: 80px; } span { white-space: nowrap; }
			b { display: inline-block; width: 20px; height: 10px; }`))

	word, label, icon := textOpWith(res, "word"), textOpWith(res, "label"), findBox(t, res, "b")
	if word == nil || label == nil {
		t.Fatal("the word and the label are not painted apart")
	}

	if label.Y <= word.Y+1 {
		t.Errorf("the label is at %.1f, on the line of the word at %.1f", label.Y, word.Y)
	}

	if !near(icon.x, 0) || icon.y < word.Y {
		t.Errorf("the icon is at %.1f, %.1f, not before the label on the second line", icon.x, icon.y)
	}
}
