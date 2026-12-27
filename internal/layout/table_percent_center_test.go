package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A percentage-width table being measured must not resolve its percentage
// against the intrinsic-measure width, which gave pages an endless
// horizontal scroll.
func TestPercentTableInCenterStaysInViewport(t *testing.T) {
	t.Parallel()

	for name, src := range map[string]string{
		"center":      `<center><table width="85%"><tr><td></td></tr></table></center>`,
		"center text": `<center><table width="85%"><tr><td>x</td></tr></table></center>`,
		"inline":      `<span><table width="100%"><tr><td>x</td></tr></table></span>`,
		"plain":       `<table width="85%"><tr><td></td></tr></table>`,
	} {
		root, err := html.Parse(`<html><body>` + src + `</body></html>`)
		if err != nil {
			t.Fatal(err)
		}

		res, err := Layout(root, Options{Width: 500, Height: 600, Background: true})
		if err != nil {
			t.Fatal(err)
		}

		for _, b := range res.boxes {
			if b.x+b.w > 501 {
				t.Errorf("%s: box ends at %.0fpt in a 500pt viewport", name, b.x+b.w)

				break
			}
		}
	}
}
