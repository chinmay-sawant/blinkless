package css

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
)

func TestApplyOptionsBaseURLAndFetch(t *testing.T) {
	t.Parallel()

	fontPath := filepath.Join("..", "internal", "fonts", "assets", "LiberationMono-Regular.ttf")
	fontBytes, err := os.ReadFile(fontPath)
	if err != nil {
		t.Fatalf("read test font: %v", err)
	}

	const (
		baseURL  = "https://example.test/app/page.html"
		cssURL   = "https://example.test/app/styles/main.css"
		wideURL  = "https://example.test/app/styles/wide.css"
		fontURL  = "https://example.test/app/fonts/custom.ttf"
		docInput = `<!doctype html><html><head>` +
			`<link rel="stylesheet" href="styles/main.css">` +
			`<link rel="stylesheet" media="(min-width: 600px)" href="styles/wide.css">` +
			`<style>@font-face { font-family: 'CustomFetchFont'; src: url('fonts/custom.ttf'); }</style>` +
			`</head><body><p>hello</p></body></html>`
	)

	var seen []string
	fetch := func(_ context.Context, rawURL string) ([]byte, error) {
		seen = append(seen, rawURL)
		switch rawURL {
		case cssURL:
			return []byte("p { color: #112233; }"), nil
		case wideURL:
			return []byte("p { font-size: 24px; }"), nil
		case fontURL:
			return fontBytes, nil
		default:
			return nil, errors.New("unexpected url: " + rawURL)
		}
	}

	doc, err := html.Parse([]byte(docInput))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	styled, err := Apply(context.Background(), doc, Options{
		WidthPx:  400,
		HeightPx: 300,
		BaseURL:  baseURL,
		Fetch:    fetch,
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := len(styled.sheets); got != 2 {
		t.Fatalf("expected 2 sheets (link + inline style), got %d", got)
	}

	if styled.registry == nil || styled.registry.Lookup([]string{"CustomFetchFont"}, 400, false) == nil {
		t.Fatal("expected @font-face CustomFetchFont to be registered via Fetch")
	}

	sawCSS, sawFont := false, false
	for _, u := range seen {
		if u == cssURL {
			sawCSS = true
		}
		if u == fontURL {
			sawFont = true
		}
	}
	if !sawCSS || !sawFont {
		t.Fatalf("expected Fetch to receive %q and %q, got %v", cssURL, fontURL, seen)
	}

	// Relayout to a wider viewport must preserve BaseURL and Fetch so the
	// media-gated stylesheet loads through the same callback.
	wider, err := Relayout(context.Background(), styled, 800, 600, "", "", "")
	if err != nil {
		t.Fatalf("Relayout: %v", err)
	}

	if got := len(wider.sheets); got != 3 {
		t.Fatalf("expected 3 sheets after wide Relayout, got %d", got)
	}

	sawWide := false
	for _, u := range seen {
		if u == wideURL {
			sawWide = true
		}
	}
	if !sawWide {
		t.Fatalf("expected Relayout to fetch %q via preserved Fetch, got %v", wideURL, seen)
	}
}

func TestApplyOptionsFontPaths(t *testing.T) {
	t.Parallel()

	assetsDir := filepath.Join("..", "internal", "fonts", "assets")
	fontFile := filepath.Join(assetsDir, "DejaVuSans-Regular.ttf")

	doc, err := html.Parse([]byte(`<!doctype html><html><body><p>hello</p></body></html>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	for _, tc := range []struct {
		name  string
		paths []string
	}{
		{name: "file", paths: []string{fontFile}},
		{name: "directory", paths: []string{assetsDir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			styled, err := Apply(context.Background(), doc, Options{
				WidthPx:   400,
				HeightPx:  300,
				FontPaths: tc.paths,
			})
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}

			if styled.registry == nil {
				t.Fatal("expected non-nil font registry")
			}

			if fnt := styled.registry.Lookup([]string{"DejaVu Sans"}, 400, false); fnt == nil {
				t.Fatal("expected DejaVu Sans to resolve from FontPaths")
			}
		})
	}
}
