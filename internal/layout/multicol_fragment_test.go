package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	fragPageH = 200.0
	fragLineH = 10.0
)

// fragWords lays out numbered lines in two columns below a spacer and returns
// the words of each page column, keyed "page/column", in top-to-bottom order.
func fragWords(t *testing.T, spacer, n int, extraCSS, open, closing string) map[string][]string {
	t.Helper()

	var text strings.Builder
	for i := range n {
		fmt.Fprintf(&text, "w%03d\n", i)
	}

	cssSheet := sheet(t, fmt.Sprintf(`body { margin: 0 } p { margin: 0 }
.spacer { height: %dpt }
.mc { column-count: 2; column-gap: 10pt; font-size: 8pt; line-height: %gpt; white-space: pre-line; %s }`, spacer, fragLineH, extraCSS))
	res, err := Layout(mustParse(t, `<html><body><div class="spacer"></div><div class="mc">`+
		open+text.String()+closing+`</div></body></html>`), Options{
		Width: 210, Height: fragPageH, Sheets: []*css.Stylesheet{cssSheet},
		Background: true, PaginatedPDF: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][]string{}
	ops := slices.Clone(res.Ops)
	slices.SortStableFunc(ops, func(a, b Op) int { return int(a.Y - b.Y) })

	for _, op := range ops {
		if op.Kind != OpText || !strings.HasPrefix(op.Text, "w") {
			continue
		}

		page := int(op.Y / fragPageH)
		col := 0
		if op.X > 100 {
			col = 1
		}

		// A line box must not straddle the page edge.
		if top := op.Y - float64(page)*fragPageH; top < 0.5*fragLineH || top > fragPageH {
			t.Fatalf("%s baseline %.1f straddles page %d", op.Text, op.Y, page)
		}

		key := fmt.Sprintf("%d/%d", page, col)
		got[key] = append(got[key], strings.TrimSpace(op.Text))
	}

	return got
}

func checkFragments(t *testing.T, got map[string][]string, want ...int) {
	t.Helper()

	next := 0

	for i, count := range want {
		key := fmt.Sprintf("%d/%d", i/2, i%2)
		if len(got[key]) != count {
			t.Fatalf("page/column %s holds %d lines, want %d: %v", key, len(got[key]), count, got)
		}

		for _, word := range got[key] {
			if word != fmt.Sprintf("w%03d", next) {
				t.Fatalf("page/column %s reads %s, want w%03d", key, word, next)
			}

			next++
		}
	}
}

// A multicol box that starts mid-page fills the rest of that page's columns,
// then continues on the following pages.
func TestMulticolFragmentsAcrossPages(t *testing.T) {
	t.Parallel()

	for name, wrap := range map[string][2]string{"text": {"", ""}, "p": {"<p>", "</p>"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// 100pt left on page 1, 200pt on page 2, the rest balanced.
			// A page holds one line fewer than its line boxes allow: paint
			// moves a line whose baseline plus line height crosses the edge.
			checkFragments(t, fragWords(t, 100, 75, "", wrap[0], wrap[1]), 9, 9, 19, 19, 10, 9)
		})
	}

	t.Run("auto", func(t *testing.T) {
		t.Parallel()
		checkFragments(t, fragWords(t, 100, 75, "column-fill: auto", "", ""), 9, 9, 19, 19, 19, 0)
	})

	t.Run("page top balances last page", func(t *testing.T) {
		t.Parallel()
		checkFragments(t, fragWords(t, 0, 50, "", "", ""), 19, 19, 6, 6)
	})

	t.Run("offset inside a line", func(t *testing.T) {
		t.Parallel()
		checkFragments(t, fragWords(t, 105, 40, "", "", ""), 8, 8, 12, 12)
	})

	t.Run("widows", func(t *testing.T) {
		t.Parallel()
		// Greedy columns leave one line for the last page; widows: 3 wants three.
		checkFragments(t, fragWords(t, 100, 57, "widows: 3; column-fill: auto", "", ""), 9, 9, 19, 17, 3, 0)
	})

	t.Run("orphans push to next page", func(t *testing.T) {
		t.Parallel()
		// Two lines of room, orphans: 3: nothing starts on page 1.
		checkFragments(t, fragWords(t, 180, 30, "orphans: 3", "", ""), 0, 0, 15, 15)
	})
}
