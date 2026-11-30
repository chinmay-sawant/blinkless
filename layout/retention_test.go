package layout_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// heapMB returns the live heap after a full collection.
func heapMB() float64 {
	runtime.GC()
	runtime.GC()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return float64(m.HeapAlloc) / (1 << 20)
}

// distinctPage builds a page whose text, class names and ids are unique to n,
// so every version contributes new strings to any cache that keys on them.
func distinctPage(n int) string {
	var b strings.Builder
	b.WriteString("<html><body>")

	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, `<p class="c%d-%d" id="i%d-%d">paragraph %d of version %d with some words to measure</p>`, n, i, n, i, i, n)
	}

	b.WriteString("</body></html>")

	return b.String()
}

// TestLongLivedCachesDoNotPinOldPages lays out many distinct pages and drops
// each one. Caches that outlive a page (shared text widths, attribute keys,
// retained engine state) must not keep an old page's source alive through the
// strings they key on, so the heap stays near flat instead of growing by one
// page per version.
func TestLongLivedCachesDoNotPinOldPages(t *testing.T) {
	lay := func(n int) {
		doc, err := html.Parse([]byte(distinctPage(n)))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}

		styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 640, HeightPx: 480, Media: "screen"})
		if err != nil {
			t.Fatalf("css: %v", err)
		}

		display, err := layout.DisplayList(t.Context(), styled)
		if err != nil {
			t.Fatalf("layout: %v", err)
		}

		display.Release()
	}

	for n := 0; n < 20; n++ {
		lay(n)
	}

	base := heapMB()

	for n := 20; n < 220; n++ {
		lay(n)
	}

	growth := heapMB() - base
	// One retained copy of a page is about 70 KB; 200 pinned copies would be
	// ~14 MB. The caches themselves stay within a few MB.
	if growth > 4 {
		t.Fatalf("heap grew %.1f MB over 200 distinct pages; long-lived caches are pinning old page sources", growth)
	}

	t.Logf("heap grew %.2f MB over 200 distinct pages", growth)
}
