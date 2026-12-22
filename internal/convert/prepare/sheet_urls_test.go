package prepare_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/convert/prepare"
	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/load"
	"github.com/chinmay-sawant/blinkless/internal/settings"
)

// hostSheets collects and merges fonts through a host Fetch that serves files
// by resolved URL, and records every URL it is asked for.
func hostSheets(t *testing.T, base, page string, files map[string]string) ([]*css.Stylesheet, []string) {
	t.Helper()

	var asked []string

	resources := prepare.NewResourceContext(nil, base, settings.DefaultLoadPage()).WithFetch(
		func(_ context.Context, rawURL string) ([]byte, error) {
			asked = append(asked, rawURL)

			body, ok := files[rawURL]
			if !ok {
				return nil, os.ErrNotExist
			}

			return []byte(body), nil
		})

	root, err := html.Parse(page)
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	sheets := resources.CollectSheets(t.Context(), root,
		prepare.SheetOptions{ViewportW: 600, ViewportH: 800, MediaType: "print"}, io.Discard)
	resources.MergeFontFaces(t.Context(), nil, sheets, 0, io.Discard)

	return sheets, asked
}

// sheetValues lists every declaration value of the rules in sheets.
func sheetValues(sheets []*css.Stylesheet) []string {
	var out []string

	for _, sheet := range sheets {
		for _, rule := range sheet.Rules {
			for _, decl := range rule.Decls {
				out = append(out, decl.Value)
			}
		}
	}

	return out
}

func linkPage(href string) string {
	return `<html><head><link rel="stylesheet" href="` + href + `"></head><body></body></html>`
}

func TestSheetURLsResolveAgainstTheSheet(t *testing.T) {
	t.Parallel()

	const sheetCSS = `@font-face { font-family: F; src: url("f.ttf") format("truetype") }
.a { background-image: url(img.png) }
.b { background: URL('../up.png') no-repeat; --c: url(c.png) }
.c { list-style-image: url("/root.png"); mask-image: url(#frag) }
.d { background-image: url("data:image/svg+xml,<svg a=')'/>"); content: "url(text.png)" }
@keyframes k { to { background-image: url(k.png) } }`

	for _, base := range []string{"https://host.test/page/index.html", "file:///doc/index.html"} {
		root := base[:strings.LastIndex(base, "/")+1]
		sheets, asked := hostSheets(t, base, linkPage("css/a.css"), map[string]string{root + "css/a.css": sheetCSS})

		if !slices.Contains(asked, root+"css/f.ttf") {
			t.Errorf("%s: asked %v, want the font beside the sheet", base, asked)
		}

		up := "https://host.test/page/up.png"
		rootImage := "https://host.test/root.png"

		if strings.HasPrefix(base, "file:") {
			up, rootImage = "file:///doc/up.png", "file:///root.png"
		}

		values := strings.Join(sheetValues(sheets), "\n")
		for _, want := range []string{
			`url("` + root + `css/img.png")`,
			`url("` + up + `") no-repeat`,
			`url("` + root + `css/c.png")`,
			`url("` + rootImage + `")`,
			`url(#frag)`,
			`url("data:image/svg+xml,<svg a=')'/>")`,
			`"url(text.png)"`,
		} {
			if !strings.Contains(values, want) {
				t.Errorf("%s: values lack %s:\n%s", base, want, values)
			}
		}

		if got := sheets[0].Keyframes[0].Keyframes[0].Declarations[0].Value; got != `url("`+root+`css/k.png")` {
			t.Errorf("%s: keyframe url = %s", base, got)
		}
	}
}

// A sheet in the document's own directory, and an inline style, keep the
// written address.
func TestSheetURLsBesideTheDocumentStayAsWritten(t *testing.T) {
	t.Parallel()

	for _, base := range []string{"inline", "https://host.test/index.html"} {
		page := `<html><head><link rel="stylesheet" href="a.css"><style>.s { background-image: url(s.png) }</style>` +
			`</head><body></body></html>`
		files := map[string]string{}

		for _, key := range []string{"/a.css", "https://host.test/a.css"} {
			files[key] = `.a { background-image: url(img.png) }`
		}

		sheets, _ := hostSheets(t, base, page, files)

		if got := sheetValues(sheets); !slices.Equal(got, []string{"url(img.png)", "url(s.png)"}) {
			t.Errorf("%s: values = %v", base, got)
		}
	}
}

// With the default base, a sheet in a subdirectory still resolves beside itself.
func TestSheetURLsDefaultBase(t *testing.T) {
	t.Parallel()

	sheets, asked := hostSheets(t, "inline", linkPage("styles/a.css"), map[string]string{
		"/styles/a.css":    `@import "more.css"; @font-face { font-family: F; src: url(f.ttf) }`,
		"/styles/more.css": `.m { background-image: url(deep/i.png) }`,
	})

	if !slices.Contains(asked, "/styles/f.ttf") {
		t.Errorf("asked %v, want /styles/f.ttf", asked)
	}

	if got := sheetValues(sheets); !slices.Equal(got, []string{`url("/styles/deep/i.png")`}) {
		t.Errorf("values = %v", got)
	}
}

// A sheet from the network must not name local files, directly, through
// @import, through a data: sheet, or for a font.
func TestSheetURLsNetworkSheetCannotNameLocalFiles(t *testing.T) {
	t.Parallel()

	const evil = `@import url("file:///etc/evil.css");
@font-face { font-family: F; src: url("file:///etc/font.ttf") }
@font-face { font-family: W; src: url(w.woff2) }
.a { background-image: url(file:///etc/passwd) }
.b { background-image: url( "FILE:///etc/shadow" ); --p: url(file:///etc/p) }
.c { background-image: url(/etc/passwd) }
.d { background-image: /etc/bare }
.g { background-image: secret, url(https://cdn.test/ok.png) }
.e { background-image: url(var(--q)) }
.f { list-style-image: url(C:/windows.png) }`

	nested := `@import url("data:text/css,.n%7Bbackground-image:url(/etc/nested)%7D` +
		`@import%20url(file:///etc/nested.css);");`

	for _, base := range []string{"inline", "file:///doc/index.html", "https://cdn.test/index.html"} {
		for _, body := range []string{evil, nested} {
			sheets, asked := hostSheets(t, base, linkPage("https://cdn.test/s/a.css"),
				map[string]string{"https://cdn.test/s/a.css": body})

			for _, url := range asked {
				// A remote sheet's WOFF2 stays refused even under a local document.
				if strings.HasPrefix(url, "file:") || strings.HasPrefix(url, "/") || strings.HasSuffix(url, ".woff2") {
					t.Errorf("%s: asked for %q", base, url)
				}
			}

			values := strings.ToLower(strings.Join(sheetValues(sheets), "\n"))
			for _, bad := range []string{"file:", "c:/", `(/etc`, `"/etc`, "var("} {
				if strings.Contains(values, bad) {
					t.Errorf("%s: values keep %q:\n%s", base, bad, values)
				}
			}

			if strings.HasPrefix(values, "/etc") || strings.Contains(values, "\n/etc") || strings.Contains(values, "secret") {
				t.Errorf("%s: bare path kept:\n%s", base, values)
			}
		}
	}
}

// The built-in loader with local access on: a sheet's url() reads beside the
// sheet under the ACL, and a font beside a subdirectory sheet loads.
func TestSheetURLsLocalFontBesideSheet(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	font, err := os.ReadFile("../../fonts/assets/LiberationSans-Regular.ttf")

	if err != nil {
		t.Skipf("font asset: %v", err)
	}

	if err := os.Mkdir(filepath.Join(dir, "css"), 0o700); err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string][]byte{
		"css/a.css": []byte(`@font-face { font-family: Beside; src: url(f.ttf) }`),
		"css/f.ttf": font,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, allow := range []bool{true, false} {
		global := settings.LoadGlobal{}
		if allow {
			global.Allow = []string{dir}
		}

		loader, err := load.NewLoaderWithError(global)
		if err != nil {
			t.Fatal(err)
		}

		root, err := html.Parse(linkPage("css/a.css"))
		if err != nil {
			t.Fatal(err)
		}

		resources := prepare.NewResourceContext(loader, "file://"+filepath.ToSlash(dir)+"/", settings.DefaultLoadPage())
		sheets := resources.CollectSheets(t.Context(), root, prepare.SheetOptions{MediaType: "print"}, io.Discard)
		registry := resources.MergeFontFaces(t.Context(), nil, sheets, 0, io.Discard)

		if (registry != nil) != allow {
			t.Errorf("allow=%v: font loaded = %v", allow, registry != nil)
		}
	}
}
