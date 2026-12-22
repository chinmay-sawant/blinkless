package layout_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// imageRequests lays page out with files served by URL and returns every
// address the host's image callback was asked for.
func imageRequests(t *testing.T, base, page string, files map[string]string) []string {
	t.Helper()

	doc, err := html.Parse([]byte(page))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{
		WidthPx: 200, HeightPx: 400, BaseURL: base,
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			body, ok := files[url]
			if !ok {
				return nil, os.ErrNotExist
			}

			return []byte(body), nil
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

	return slices.Compact(asked)
}

// Every property that takes an image, fed through var() by a remote sheet, must
// not hand the host a local path.
func TestVarCannotPassLocalPathsFromARemoteSheet(t *testing.T) {
	t.Parallel()

	props := []string{
		"background-image: var(--v)",
		"background: var(--v)",
		"list-style-image: var(--v); display: list-item",
		"list-style: var(--v); display: list-item",
		"list-style: var(--v) inside; display: list-item",
		"border: 4px solid; border-image-source: var(--v)",
		"border: 4px solid; border-image: var(--v) 1",
		"mask-image: var(--v)",
		"mask: var(--v)",
		"mask-border-source: var(--v)",
		"shape-outside: var(--v); float: left; width: 9px",
		"content: var(--v)",
	}
	values := []string{
		`--v: /etc/passwd`,
		`--v: "/etc/passwd"`,
		`--v: "url(/etc/passwd)"`,
		`--v: url(file:///etc/passwd)`,
		`--u: url; --v: var(--u)(/etc/passwd)`,
		`--u: ur; --w: l(/etc/passwd); --v: var(--u)var(--w)`,
		`--u: url(; --w: /etc/passwd); --v: var(--u)var(--w)`,
		`--q: "; --s: "url(/etc/passwd)"; --v: var(--q)var(--s)`,
	}
	uses := []string{
		"url(var(--v))",
	}

	for _, value := range values {
		for _, prop := range append(props, "background-image: "+uses[0]) {
			sheet := `.b::before { content: "x" } .a, .b::before { height: 20px; ` + prop + ` } :root { ` + value + ` }`
			// The remote sheet uses its own variable, and so does a local style.
			for _, page := range []string{
				`<link rel="stylesheet" href="https://cdn.test/a.css"><div class="a">a</div><div class="b"></div>`,
				`<link rel="stylesheet" href="https://cdn.test/v.css"><style>.b::before { content: "x" } ` +
					`.a, .b::before { height: 20px; ` +
					prop + ` }</style><div class="a">a</div><div class="b"></div>`,
			} {
				got := imageRequests(t, "file:///doc/index.html", page, map[string]string{
					"https://cdn.test/a.css": sheet,
					"https://cdn.test/v.css": `:root { ` + value + ` }`,
				})
				if len(got) != 0 {
					t.Errorf("%q with %q: image callback got %q", prop, value, got)
				}
			}
		}
	}
}

// A relative url() in a custom property resolves against the sheet that uses
// var(), not the one that declares it (CSSWG issue 757, and Chrome).
func TestCustomPropertyURLResolvesWhereItIsUsed(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"file:///doc/Def/def.css": `:root { --bg: url(x.png) }`,
		"file:///doc/use/use.css": `#a, #e { height: 9px; background-image: var(--bg) }` +
			`#b { height: 9px; background-image: var(--none, url(f.png)) }`,
	}
	page := `<link rel="stylesheet" href="Def/def.css"><link rel="stylesheet" href="use/use.css">` +
		`<div id="a"></div><div id="b"></div><div id="d" style="height:9px;background-image:var(--bg)"></div>`

	got := imageRequests(t, "file:///doc/index.html", page, files)
	want := []string{"file:///doc/use/f.png", "file:///doc/use/x.png", "x.png"}

	if !slices.Equal(got, want) {
		t.Fatalf("image callback got %q, want %q", got, want)
	}
}

// Images written as CSS requires still load through var().
func TestVarStillPassesImages(t *testing.T) {
	t.Parallel()

	page := `<style>:root { --u: url(a.png); --l: url(b.png), linear-gradient(red, blue) }` +
		`#a { height: 9px; background-image: var(--u) } #b { height: 9px; background: var(--l) }` +
		`#c { display: list-item; list-style: var(--u) inside }</style>` +
		`<div id="a"></div><div id="b"></div><div id="c">c</div>`

	got := imageRequests(t, "", page, nil)
	if want := []string{"a.png", "b.png"}; !slices.Equal(got, want) {
		t.Fatalf("image callback got %q, want %q", got, want)
	}
}

// A string is text: content must not load it, and var() in it stays written.
func TestStringsAreNotImagesOrVariables(t *testing.T) {
	t.Parallel()

	page := `<style>:root { --x: secret } div::before { content: "url(a.png)" }</style><div>d</div>`
	if got := imageRequests(t, "", page, nil); len(got) != 0 {
		t.Fatalf("image callback got %q", got)
	}
}

// The base a var() carries survives shorthands, pseudo-elements, mixed-case
// directories and chains of custom properties.
func TestVarBaseSurvivesShorthandsAndPseudoElements(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"file:///doc/My%20Use/use.css": `#a { height: 9px; background: var(--a) no-repeat }` +
			`#b { border: 4px solid; border-image: var(--b) 1; height: 9px }` +
			`#c { display: list-item; list-style: var(--c) }` +
			`#d::before { content: var(--d) }` +
			`#e { height: 9px; background-image: var(--none, var(--e)) }`,
	}
	page := `<style>:root { --a: url(a.png); --b: url(b.png); --c: url(c.png); --d: url(d.png);` +
		`--e: var(--f); --f: url(e.png) }</style><link rel="stylesheet" href="My%20Use/use.css">` +
		`<div id="a"></div><div id="b"></div><div id="c">c</div><div id="d">d</div><div id="e"></div>`

	got := imageRequests(t, "file:///doc/index.html", page, files)

	var want []string
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		want = append(want, "file:///doc/My%20Use/"+name+".png")
	}

	if !slices.Equal(got, want) {
		t.Fatalf("image callback got %q, want %q", got, want)
	}
}

// A sheet cannot write its own var() base, and @property initial values obey
// the same rules as declarations.
func TestSheetCannotForgeAVarBaseOrAnInitialValue(t *testing.T) {
	t.Parallel()

	sheets := []string{
		"#a { height: 9px; background-image: var(--x\x01file:///etc/) }",
		`@property --y { syntax: "*"; inherits: false; initial-value: url(file:///etc/passwd) }` +
			`#a { height: 9px; background-image: var(--y) }`,
	}

	for _, sheet := range sheets {
		got := imageRequests(t, "file:///doc/index.html",
			`<style>:root { --x: url(passwd) }</style><link rel="stylesheet" href="https://cdn.test/a.css"><div id="a"></div>`,
			map[string]string{"https://cdn.test/a.css": sheet})

		for _, url := range got {
			if !strings.HasPrefix(url, "https://cdn.test/") {
				t.Errorf("%q: image callback got %q", sheet, got)
			}
		}
	}
}

// content takes var() like any other property.
func TestContentResolvesVar(t *testing.T) {
	t.Parallel()

	page := `<style>:root { --u: url(a.png); --t: "written" } #a::before { content: var(--u) }` +
		`#b::before { content: var(--t) }</style><div id="a"></div><div id="b"></div>`

	if got := imageRequests(t, "", page, nil); !slices.Equal(got, []string{"a.png"}) {
		t.Fatalf("image callback got %q", got)
	}

	doc, err := html.Parse([]byte(page))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 200, HeightPx: 200})
	if err != nil {
		t.Fatal(err)
	}

	list, err := layout.DisplayList(t.Context(), styled)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(list.Ops, func(op layout.DisplayOp) bool { return op.Text == "written" }) {
		t.Fatal("content: var() text not placed")
	}
}
