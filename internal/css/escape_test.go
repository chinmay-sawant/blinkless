package css

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestEscapedSelectorsMatch checks that a selector's escapes stand for the
// characters they name. Utility class names such as md:flex or w-1/2 can only
// be written that way.
func TestEscapedSelectorsMatch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		selector string
		element  string
		want     bool
	}{
		{`.md\:flex`, `<p class="md:flex"></p>`, true},
		{`.md\:flex`, `<p class="md flex"></p>`, false},
		{`.w-1\/2`, `<p class="w-1/2"></p>`, true},
		{`.p-0\.5`, `<p class="p-0.5"></p>`, true},
		{`.p-0\.5`, `<p class="p-0 5"></p>`, false},
		{`.\[a\=\'b\'\]`, `<p class="[a='b']"></p>`, true},
		{`.a\,b`, `<p class="a,b"></p>`, true},
		{`.\32 xl`, `<p class="2xl"></p>`, true},
		{`.\000032xl`, `<p class="2xl"></p>`, true},
		{`.\32\/3`, `<p class="2/3"></p>`, true},
		{`.caf\e9`, `<p class="café"></p>`, true},
		{`.\é`, `<p class="é"></p>`, true},
		{`#a\:b`, `<p id="a:b"></p>`, true},
		{`p.md\:x.y`, `<p class="y md:x"></p>`, true},
		{`body > .\32 xl.\33 xl`, `<p class="2xl 3xl"></p>`, true},
		{`:not(.md\:x)`, `<p class="md:x"></p>`, false},
		{`:is(.a\), .b\()`, `<p class="b("></p>`, true},
		{`[data\:x]`, `<p data:x="1"></p>`, true},
		{`[class*="md\:"]`, `<p class="md:flex"></p>`, true},
		{`[title="a\"b"]`, `<p title='a"b'></p>`, true},
		{`[title=a\ b]`, `<p title="a b"></p>`, true},
		{`.foo\-bar`, `<p class="foo-bar"></p>`, true},
	}

	for _, testCase := range cases {
		sheet, err := Parse(testCase.selector + ` { color: red }`)
		if err != nil {
			t.Errorf("%s: %v", testCase.selector, err)

			continue
		}

		if len(sheet.Rules) != 1 || len(sheet.Rules[0].Selectors) != 1 {
			t.Errorf("%s: parsed into %d rules, want one with one selector", testCase.selector, len(sheet.Rules))

			continue
		}

		root := treeFor(t, `<html><body>`+testCase.element+`</body></html>`)

		var node *html.Node

		for _, child := range root.FirstChild("html").FirstChild("body").Children {
			if child.Type == html.ElementNode {
				node = child
			}
		}

		if got := Match(sheet.Rules[0].Selectors[0], node); got != testCase.want {
			t.Errorf("Match(%s, %s) = %v, want %v", testCase.selector, testCase.element, got, testCase.want)
		}
	}
}

// TestInvalidEscapedSelectors checks that an escape does not make a bad
// identifier good.
func TestInvalidEscapedSelectors(t *testing.T) {
	t.Parallel()

	for _, selector := range []string{`.2\/3`, `.a\`, `.a$\:b`, "#a\\\nb"} {
		if _, ok := parseSelector(selector); ok {
			t.Errorf("parseSelector(%q) succeeded, want an error", selector)
		}
	}
}

// TestEscapedQuoteKeepsSheet checks that an escaped quote, bracket or brace in
// a selector opens nothing. An escaped quote used to be read as the start of a
// string that never ends, which lost the whole sheet.
func TestEscapedQuoteKeepsSheet(t *testing.T) {
	t.Parallel()

	for _, selector := range []string{
		`.a\'b`, `.a\"b`, `.a\{b`, `.a\}b`, `.a\(b`, `.a\[b`, `.a\;b`, `.a\/\*b`,
		`.before\:content-\[\'\'\]:before`,
	} {
		for _, source := range []string{
			`p { margin: 0 } ` + selector + ` { color: red } /* note */ q { margin: 0 }`,
			`@media all { p { margin: 0 } ` + selector + ` { color: red } /* note */ q { margin: 0 } }`,
		} {
			sheet, err := Parse(source)
			if err != nil {
				t.Errorf("%s: %v", source, err)

				continue
			}

			if len(sheet.Rules) != 3 {
				t.Errorf("%s: %d rules, want 3", source, len(sheet.Rules))
			}
		}
	}
}

func TestUnescape(t *testing.T) {
	t.Parallel()

	for source, want := range map[string]string{
		`plain`:     `plain`,
		`a\:b`:      `a:b`,
		`\41 b`:     `Ab`,
		`\41  b`:    `A b`,
		`\0000411`:  `A1`,
		"\\41\r\nb": `Ab`,
		`\0`:        "\uFFFD",
		`\110000`:   "\uFFFD",
		`\d800`:     "\uFFFD",
		`\1F600`:    "\U0001F600",
		"a\\\nb":    `ab`,
		`trailing\`: `trailing`,
		`\\`:        `\`,
	} {
		if got := unescape(source); got != want {
			t.Errorf("unescape(%q) = %q, want %q", source, got, want)
		}
	}
}
