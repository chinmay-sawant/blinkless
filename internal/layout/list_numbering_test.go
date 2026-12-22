package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

func opTexts(t *testing.T, body, author string, kind OpKind) string {
	t.Helper()

	var got []string

	res := layoutHTML(t, `<html><body>`+body+`</body></html>`, []*css.Stylesheet{sheet(t, author)}...)
	for _, op := range opsOfKind(res, kind) {
		got = append(got, op.Text)
	}

	return strings.Join(got, " ")
}

// Items wrapped in other elements keep counting in their list.
func TestListNumberingThroughWrappers(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, body, want string }{
		{"div", `<ol><li>a</li><div><li>b</li></div><li>c</li></ol>`, "1. 2. 3."},
		{"nested list", `<ol><div><li>a<ol><li>x</li></ol></li></div><li>b</li></ol>`, "1. 1. 2."},
		{"reversed", `<ol reversed><div><li>a</li><li>b</li></div><li>c</li></ol>`, "3. 2. 1."},
		{"stray items", `<div style="list-style-type:decimal"><li>a</li><li>b</li></div><div style="list-style-type:decimal"><li>c</li></div>`, "1. 2. 1."},
		{"leading zero", `<ol start="-1" style="list-style-type:decimal-leading-zero">` +
			`<li>a</li><li>b</li><li>c</li><li value="10">d</li></ol>`, "-1. 00. 01. 10."},
	}

	for _, tc := range cases {
		if got := opTexts(t, tc.body, `li { list-style-position: outside }`, OpBullet); got != tc.want {
			t.Errorf("%s: markers = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// counter(list-item) prints the number the marker shows.
func TestCounterListItem(t *testing.T) {
	t.Parallel()

	const before = `ol, ul { list-style: none } li::before { content: counter(list-item) ";" }`

	const nested = `ol, ul { list-style: none } li::before { content: counters(list-item, ".") ";" }`

	cases := []struct{ name, body, author, want string }{
		{"start", `<ol start="5"><li></li><li></li></ol>`, before, "5; 6;"},
		{"reversed", `<ol reversed><li></li><div><li></li></div></ol>`, before, "2; 1;"},
		{"value", `<ol><li value="7"></li><li></li></ol>`, before, "7; 8;"},
		{"ul", `<ul><li></li><li></li></ul>`, before, "1; 2;"},
		{"nested", `<ol start="3"><li><ol><li></li><li></li></ol></li><li></li></ol>`, nested, "3; 3.1; 3.2; 4;"},
		{"style", `<ol start="9"><li></li><li></li></ol>`,
			`ol { list-style: none } li::before { content: counter(list-item, decimal-leading-zero) }`, "09 10"},
		{"counters style", `<ol><li><ol><li></li></ol></li></ol>`,
			`ol { list-style: none } li::before { content: counters(list-item, "-", upper-roman) ";" }`, "I; I-I;"},
	}

	for _, tc := range cases {
		if got := opTexts(t, tc.body, tc.author, OpText); got != tc.want {
			t.Errorf("%s: text = %q, want %q", tc.name, got, tc.want)
		}
	}
}
