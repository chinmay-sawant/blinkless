package layout_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// The host's image callback gets the address resolved against the stylesheet
// that wrote it, and a remote sheet cannot hand it a local file.
func TestSheetImageURLsReachTheHostResolved(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<html><head><link rel="stylesheet" href="https://cdn.test/s/a.css"></head>` +
		`<body><div class="a">a</div><div class="b">b</div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{
		WidthPx: 200, HeightPx: 200, BaseURL: "file:///doc/index.html",
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			if url != "https://cdn.test/s/a.css" {
				return nil, os.ErrNotExist
			}

			return []byte(`.a { height: 20px; background-image: url(img.png) }` +
				`.b { height: 20px; background-image: url(file:///etc/passwd) }`), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var asked []string

	if _, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		Images: func(src string) ([]byte, error) {
			asked = append(asked, src)

			return nil, os.ErrNotExist
		},
	}); err != nil {
		t.Fatal(err)
	}

	slices.Sort(asked)

	if asked = slices.Compact(asked); !slices.Equal(asked, []string{"https://cdn.test/s/img.png"}) {
		t.Fatalf("image callback got %q", asked)
	}
}
