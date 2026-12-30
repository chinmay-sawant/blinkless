package layout

import "testing"

// Only a list-item box has a marker. An li with another display has none, and
// any element with display: list-item has one.
func TestMarkerNeedsListItem(t *testing.T) {
	t.Parallel()

	const list = `<ul><li>a</li><li>b</li></ul>`

	const ordered = `<ol><li>a</li><li>b</li></ol>`

	for _, tc := range []struct {
		name, body, css string
		want            int
	}{
		{"default", list, "", 2},
		{"ordered", ordered, "", 2},
		{"block", list, "li { display: block }", 0},
		{"ordered block", ordered, "li { display: block }", 0},
		{"inline-block", list, "li { display: inline-block }", 0},
		{"inline", list, "li { display: inline }", 0},
		{"flex", list, "li { display: flex }", 0},
		{"block in a flex list", list, "ul { display: flex } li { display: block }", 0},
		{"flex list", list, "ul { display: flex }", 2},
		{"one block", list, "li:first-child { display: block }", 1},
		{"float", list, "li { float: left }", 2},
		{"absolute", list, "li { position: absolute }", 2},
		{"inline-block float", list, "li { display: inline-block; float: left }", 0},
		{"list-style none", list, "li { list-style: none }", 0},
		{"div as list item", `<div>a</div><div>b</div>`, "div { display: list-item; margin-left: 40px }", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body>`+tc.body+`</body></html>`, sheet(t, tc.css))
			got := 0

			for _, op := range res.Ops {
				if op.Kind != opKindNoop && (op.Kind != OpText || op.Text != "a" && op.Text != "b") {
					got++
				}
			}

			if got != tc.want {
				t.Errorf("%d markers, want %d", got, tc.want)
			}
		})
	}
}

// Without a marker the text does not leave room for one.
func TestNoInsideMarkerIndentForBlockItem(t *testing.T) {
	t.Parallel()

	textX := func(css string) float64 {
		res := layoutHTML(t, `<html><body><ul><li>a</li></ul></body></html>`, sheet(t, css))
		for _, op := range res.Ops {
			if op.Kind == OpText && op.Text == "a" {
				return op.X
			}
		}

		t.Fatal("no text")

		return 0
	}

	want := textX("li { list-style: none }")
	if got := textX("li { list-style-position: inside; display: block }"); got != want {
		t.Errorf("text at %v, want %v", got, want)
	}

	if got := textX("li { list-style-position: inside }"); got <= want {
		t.Errorf("text of a list item at %v, want it after %v", got, want)
	}
}
