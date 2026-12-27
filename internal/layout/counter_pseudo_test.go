package layout

import (
	"strings"
	"testing"
)

// Wikipedia letters its citation back-links with a counter that the ::before
// of each link increments.
func TestCounterIncrementOnPseudoElement(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><p><span class="back"><a>x</a> <a>y</a> <a>z</a></span></p></body></html>`, sheet(t, `
.back { counter-reset: link; }
.back a::before { counter-increment: link; content: counter(link, lower-alpha); }
`))

	if got := strings.ReplaceAll(joinedPaintText(res), " ", ""); got != "axbycz" {
		t.Fatalf("painted %q, want a, b and c before the links", got)
	}
}
