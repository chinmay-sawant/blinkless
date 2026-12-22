package css_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
)

// Apply loads one document, so its warnings carry no object number.
func TestApplyWarningsNameNoObject(t *testing.T) {
	t.Parallel()

	var page strings.Builder

	page.WriteString(`<link rel="stylesheet" href="missing.css"><style>`)

	// More sources than the fetch cap, so the cap warning is written too.
	for i := range 80 {
		page.WriteString(`@font-face { font-family: f; src: url(f` + strings.Repeat("x", i) + `.ttf) }`)
	}

	page.WriteString(`</style>`)

	doc, err := html.Parse([]byte(page.String()))
	if err != nil {
		t.Fatal(err)
	}

	var log strings.Builder

	if _, err := css.Apply(t.Context(), doc, css.Options{
		WidthPx: 100, HeightPx: 100, Log: &log,
		Fetch: func(context.Context, string) ([]byte, error) { return nil, os.ErrNotExist },
	}); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"missing.css", "@font-face src", "further font fetches"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log lacks %q:\n%.300s", want, log.String())
		}
	}

	if strings.Contains(log.String(), "object ") {
		t.Errorf("log names an object:\n%.300s", log.String())
	}
}
