package layout

import (
	"strings"
	"testing"
)

// List numbering follows <ol start>, <ol reversed> and <li value>, and author
// list-item counters win over those attributes.
func TestListOrdinalAttributes(t *testing.T) {
	t.Parallel()

	const three = `<li>a</li><li>b</li><li>c</li>`

	cases := []struct{ name, list, want string }{
		{"default", `<ol>` + three + `</ol>`, "1. 2. 3."},
		{"start", `<ol start="100">` + three + `</ol>`, "100. 101. 102."},
		{"negative start", `<ol start="-1">` + three + `</ol>`, "-1. 0. 1."},
		{"invalid start", `<ol start="abc">` + three + `</ol>`, "1. 2. 3."},
		{"trailing junk", `<ol start=" +7px">` + three + `</ol>`, "7. 8. 9."},
		{"overflow start", `<ol start="99999999999">` + three + `</ol>`, "1. 2. 3."},
		{"reversed", `<ol reversed>` + three + `</ol>`, "3. 2. 1."},
		{"reversed start", `<ol reversed start="10">` + three + `</ol>`, "10. 9. 8."},
		{"reversed hidden item", `<ol reversed><li>a</li><li style="display:none">x</li><li>b</li></ol>`, "2. 1."},
		{"value", `<ol><li>a</li><li value="10">b</li><li>c</li><li value="x">d</li></ol>`, "1. 10. 11. 12."},
		{"reversed value", `<ol reversed><li>a</li><li value="10">b</li><li>c</li></ol>`, "3. 10. 9."},
		{"ul value", `<ul style="list-style-type:decimal"><li value="4">a</li><li>b</li></ul>`, "4. 5."},
		{"alpha below range", `<ol type="a" style="list-style-type:lower-alpha" start="0">` + three + `</ol>`, "0. a. b."},
		{"counter-reset wins", `<ol start="100" style="counter-reset:list-item 5">` + three + `</ol>`, "6. 7. 8."},
		{"other counter", `<ol start="100" style="counter-reset:foo">` + three + `</ol>`, "100. 101. 102."},
		{"counter-set wins", `<ol><li value="3" style="counter-set:list-item 20">a</li><li>b</li></ol>`, "20. 21."},
		{"counter-increment", `<ol><li style="counter-increment:list-item 5">a</li><li>b</li></ol>`, "5. 6."},
	}

	for _, tc := range cases {
		var got []string
		for _, op := range opsOfKind(layoutHTML(t, `<html><body>`+tc.list+`</body></html>`), OpBullet) {
			got = append(got, op.Text)
		}

		if joined := strings.Join(got, " "); joined != tc.want {
			t.Errorf("%s: markers = %q, want %q", tc.name, joined, tc.want)
		}
	}
}
