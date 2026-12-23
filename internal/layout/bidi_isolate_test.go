package layout

import (
	"strings"
	"testing"
)

// In a right-to-left paragraph an isolate is neutral to its neighbors, so it
// moves to the far end and the punctuation before it follows, as in Chrome.
func TestIsolateIsNeutralInRightToLeftParagraph(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		`C: <bdo dir="ltr">abc def</bdo>`,
		`C: <span style="unicode-bidi:isolate">abc def</span>`,
	} {
		res := layoutHTML(t, `<html><body style="margin:0"><div dir="rtl">`+body+`</div></body></html>`)

		var painted strings.Builder

		for _, op := range opsOfKind(res, OpText) {
			painted.WriteString(op.Text)
		}

		got := strings.Join(strings.Fields(painted.String()), " ")
		if !strings.HasPrefix(got, "abc def") || !strings.HasSuffix(got, ":C") {
			t.Errorf("%s: painted %q, want the isolate first and \":C\" last", body, got)
		}
	}
}
