package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

func TestUnresolvedMaskImageURLDoesNotEmitEmptyMaskDescriptor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		style    string
		resolver func(string) ([]byte, error)
	}{
		{
			name:  "unresolved data URI without resolver",
			style: `mask-image:url("data:image/svg+xml;base64,")`,
		},
		{
			name:  "unresolved external URL without resolver",
			style: `mask-image:url(missing-icon.svg)`,
		},
		{
			name:  "undecodable raster bytes from resolver",
			style: `mask-image:url(broken.svg)`,
			resolver: func(string) ([]byte, error) {
				return []byte("not-a-valid-image"), nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root, err := html.Parse(`<html><body style="margin:0"><div style="width:40px;height:40px;background:#369;` +
				tc.style + `">icon</div></body></html>`)
			if err != nil {
				t.Fatal(err)
			}

			res, err := Layout(root, Options{
				Width:      200,
				Height:     200,
				Background: true,
				Images:     tc.resolver,
			})
			if err != nil {
				t.Fatal(err)
			}

			for i, op := range res.Ops {
				if g := op.Group(); g != nil && g.Mask != nil {
					t.Fatalf("op[%d] emitted unexpected Mask descriptor %+v for unresolved mask-image", i, g.Mask)
				}
			}
		})
	}
}
