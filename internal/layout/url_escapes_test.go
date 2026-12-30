package layout

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestEscapedDataURL: an inline SVG whose quotes are escaped is drawn, as a
// background and as a mask, like one with single quotes.
func TestEscapedDataURL(t *testing.T) {
	t.Parallel()

	const svg = `url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\"><path d=\"M0 0h20v20z\"/></svg>")`

	draw := func(style string) *Result {
		res, err := Layout(mustParse(t, `<html><body><div></div></body></html>`), Options{
			Width: testViewport, Height: 800, Background: true,
			Sheets: []*css.Stylesheet{sheet(t, `div { width: 20px; height: 20px; `+style+` }`)},
			Images: func(address string) ([]byte, error) {
				_, data, ok := strings.Cut(address, "utf8,")
				if !ok {
					return nil, errors.New("not the picture")
				}

				data, err := url.PathUnescape(data)

				return []byte(data), err
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		return res
	}

	if len(opsOfKind(draw(`background-image: `+svg), OpImage)) == 0 {
		t.Error("the background is not drawn")
	}

	masked := false

	for _, op := range opsOfKind(draw(`background: red; mask-image: `+svg), OpFillRect) {
		for group := op.Group(); group != nil; group = group.Parent {
			masked = masked || group.Mask != nil && len(group.Mask.Layers) == 1 && len(group.Mask.Layers[0].ImageBytes) > 0
		}
	}

	if !masked {
		t.Error("the box has no mask")
	}
}
