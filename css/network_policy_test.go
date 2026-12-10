package css_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
)

func linkedSheetServer(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte("#bar { background-color: #123456 }"))
	}))
	t.Cleanup(srv.Close)

	return srv
}

// TestApplyDefaultAllowsLoopbackSheet pins the unchanged default.
func TestApplyDefaultAllowsLoopbackSheet(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	srv := linkedSheetServer(t, &hits)
	source := `<link rel="stylesheet" href="` + srv.URL + `/a.css"><div id="bar">x</div>`

	styled, err := css.Apply(t.Context(), mustDoc(t, source), css.Options{WidthPx: 200, HeightPx: 100})
	if err != nil {
		t.Fatal(err)
	}

	if got := sheetCount(t, styled); got != 1 || hits.Load() == 0 {
		t.Fatalf("default policy: sheets = %d, hits = %d, want the loopback sheet fetched", got, hits.Load())
	}
}

// TestApplyRestrictNetworkBlocksLoopbackSheet checks the opt-in policy,
// including after Relayout rebuilds the sheets.
func TestApplyRestrictNetworkBlocksLoopbackSheet(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	srv := linkedSheetServer(t, &hits)
	source := `<link rel="stylesheet" media="(min-width:400px)" href="` + srv.URL + `/a.css"><div id="bar">x</div>`

	styled, err := css.Apply(t.Context(), mustDoc(t, source),
		css.Options{WidthPx: 200, HeightPx: 100, RestrictNetwork: true})
	if err != nil {
		t.Fatal(err)
	}

	wide, err := css.Relayout(t.Context(), styled, 800, 600, "", "", "")
	if err != nil {
		t.Fatal(err)
	}

	if got := sheetCount(t, wide); got != 0 || hits.Load() != 0 {
		t.Fatalf("restricted policy: sheets = %d, hits = %d, want the loopback sheet refused", got, hits.Load())
	}
}

// TestApplyCapsFetchedSheetBody checks that a linked sheet over 32 MiB is
// refused instead of read up to the loader's 100 MiB default.
func TestApplyCapsFetchedSheetBody(t *testing.T) {
	t.Parallel()

	const size = 33 << 20

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Header().Set("Content-Length", "34603008") // 33 MiB
		chunk := []byte(strings.Repeat(" ", 1<<20))

		for range size >> 20 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)

	source := `<link rel="stylesheet" href="` + srv.URL + `/big.css"><div id="bar">x</div>`

	styled, err := css.Apply(t.Context(), mustDoc(t, source), css.Options{WidthPx: 200, HeightPx: 100})
	if err != nil {
		t.Fatal(err)
	}

	if got := sheetCount(t, styled); got != 0 {
		t.Fatalf("sheets = %d, want the 33 MiB sheet refused", got)
	}
}
