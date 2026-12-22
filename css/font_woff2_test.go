package css_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// TestApplyWOFF2FontFace loads a transformed WOFF2 face from a data: URL and
// from a host-served local file, and reports the refused sources on Log.
func TestApplyWOFF2FontFace(t *testing.T) {
	t.Parallel()

	woff2, err := os.ReadFile(filepath.Join("..", "internal", "fonts", "testdata", "fixture.woff2"))
	if err != nil {
		t.Fatal(err)
	}

	sources := map[string]string{
		"unquoted data": "url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(woff2) + ")",
		"quoted data": `url("data:font/woff2;base64,` + base64.StdEncoding.EncodeToString(woff2) +
			`") format("woff2")`,
		"local file": `url("face.woff2") format("woff2")`,
	}

	for name, src := range sources {
		var log bytes.Buffer

		doc, err := html.Parse([]byte(`<style>@font-face{font-family:Fixture;src:` + src + `}
@font-face{font-family:Remote;src:url(https://example.invalid/a.woff2)}
p{font-family:Fixture}</style><p>ABC</p>`))
		if err != nil {
			t.Fatal(err)
		}

		styled, err := css.Apply(context.Background(), doc, css.Options{
			WidthPx: 400, HeightPx: 300, Log: &log,
			Fetch: func(context.Context, string) ([]byte, error) { return woff2, nil },
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		list, err := layout.DisplayList(context.Background(), styled)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got := textFamilies(list); !strings.Contains(got, "Fixture") {
			t.Errorf("%s: text faces = %q, log = %q", name, got, log.String())
		}

		if !strings.Contains(log.String(), "a.woff2") || strings.Contains(log.String(), "Fixture") {
			t.Errorf("%s: log = %q, want only the network refusal", name, log.String())
		}
	}
}

// textFamilies lists the face names the text operations carry. A merged
// @font-face takes its CSS family name as the PostScript name.
func textFamilies(list *layout.Display) string {
	var names []string

	for _, op := range list.Ops {
		if op.Font != nil {
			names = append(names, op.Font.PostScriptName)
		}
	}

	return strings.Join(names, ",")
}
