package layout

import (
	"strings"
	"testing"
	"time"
)

// Many counter pseudo-elements in a large document must not re-walk the whole
// document once each, which froze the browser on reference-heavy pages.
func TestCounterPseudoElementsScale(t *testing.T) {
	const n = 1500

	cssSheet := sheet(t, `
body { counter-reset: ref; }
p { counter-increment: ref; }
p::before { content: "[" counter(ref) "]"; }
a.x span.y::after { content: "z"; }
`)
	start := time.Now()
	res := layoutHTML(t, "<html><body>"+strings.Repeat("<p><em>a</em> <em>b</em> <em>c</em></p>", n)+"</body></html>", cssSheet)
	elapsed := time.Since(start)

	if got := joinedPaintText(res); !strings.Contains(got, "[1500]") {
		t.Fatal("last counter value missing")
	}

	t.Logf("laid out %d counters in %s", n, elapsed)

	if elapsed > 20*time.Second {
		t.Fatalf("layout took %s", elapsed)
	}
}
