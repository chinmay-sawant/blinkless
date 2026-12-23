package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// border-radius clips background images and gradients, not only the color.
func TestBackgroundImageFollowsBorderRadius(t *testing.T) {
	t.Parallel()

	for name, style := range map[string]string{
		"two color": "background:linear-gradient(135deg,red,blue)",
		"one axis":  "background:linear-gradient(red,blue)",
		"tiled":     "background:linear-gradient(red,blue);background-size:21px 21px",
	} {
		res := layoutHTML(t, `<div style="width:42px;height:42px;border-radius:50%;`+style+`"></div>`)
		images := opsOfKind(res, OpImage)

		if len(images) == 0 {
			t.Fatalf("%s: no image ops", name)
		}

		img, err := png.Decode(bytes.NewReader(images[0].Image))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		bounds := img.Bounds()
		if _, _, _, corner := img.At(0, 0).RGBA(); corner != 0 {
			t.Errorf("%s: corner alpha %d, want 0", name, corner)
		}

		if _, _, _, inner := img.At(bounds.Dx()-1, bounds.Dy()-1).RGBA(); name == "tiled" && inner != 0xffff {
			t.Errorf("%s: tile corner inside the circle has alpha %d, want opaque", name, inner)
		}

		// A circle needs enough pixels for a smooth edge.
		if name != "tiled" && bounds.Dx() < 100 {
			t.Errorf("%s: mask is %dpx wide", name, bounds.Dx())
		}
	}
}

func TestMaskNRGBAWithRoundedInsetMatchesGenericShape(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		w, h           int
		relX, relY     float64
		drawnW, drawnH float64
		refW, refH     float64
		shape          clipPathShape
	}{
		{
			name:   "border-radius asymmetric masthead",
			w:      160,
			h:      60,
			drawnW: 400,
			drawnH: 60,
			refW:   400,
			refH:   60,
			shape: clipPathShape{
				kind:    clipPathInset,
				rounded: true,
				cornerX: [4]clipPathLength{{value: 7}, {value: 22}, {value: 7}, {value: 22}},
				cornerY: [4]clipPathLength{{value: 7}, {value: 22}, {value: 7}, {value: 22}},
			},
		},
		{
			name:   "circle overlapping radii",
			w:      84,
			h:      84,
			drawnW: 42,
			drawnH: 42,
			refW:   42,
			refH:   42,
			shape: clipPathShape{
				kind:    clipPathInset,
				rounded: true,
				cornerX: [4]clipPathLength{{value: 30}, {value: 30}, {value: 30}, {value: 30}},
				cornerY: [4]clipPathLength{{value: 30}, {value: 30}, {value: 30}, {value: 30}},
			},
		},
		{
			name:   "offset tile touching bottom-right corner",
			w:      64,
			h:      64,
			relX:   20,
			relY:   20,
			drawnW: 22,
			drawnH: 22,
			refW:   42,
			refH:   42,
			shape: clipPathShape{
				kind:    clipPathInset,
				rounded: true,
				cornerX: [4]clipPathLength{{value: 10}, {value: 14}, {value: 18}, {value: 8}},
				cornerY: [4]clipPathLength{{value: 10}, {value: 12}, {value: 16}, {value: 10}},
			},
		},
		{
			name:   "nonzero inset with rounded corners",
			w:      100,
			h:      80,
			drawnW: 100,
			drawnH: 80,
			refW:   100,
			refH:   80,
			shape: clipPathShape{
				kind:    clipPathInset,
				rounded: true,
				top:     clipPathLength{value: 8},
				right:   clipPathLength{value: 12},
				bottom:  clipPathLength{value: 10},
				left:    clipPathLength{value: 6},
				cornerX: [4]clipPathLength{{value: 12}, {value: 18}, {value: 10}, {value: 14}},
				cornerY: [4]clipPathLength{{value: 10}, {value: 14}, {value: 16}, {value: 12}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := image.NewNRGBA(image.Rect(0, 0, tc.w, tc.h))
			want := image.NewNRGBA(image.Rect(0, 0, tc.w, tc.h))

			for y := range tc.h {
				for x := range tc.w {
					c := color.NRGBA{R: uint8(x * 3), G: uint8(y * 5), B: 180, A: uint8(100 + (x+y)%156)}
					got.SetNRGBA(x, y, c)
					want.SetNRGBA(x, y, c)
				}
			}

			scaleX := tc.drawnW / float64(tc.w)
			scaleY := tc.drawnH / float64(tc.h)

			maskNRGBAWithRoundedInset(got, tc.w, tc.h, tc.shape, tc.relX, tc.relY, scaleX, scaleY, tc.refW, tc.refH)
			maskNRGBAWithShape(want, tc.w, tc.h, tc.shape, tc.relX, tc.relY, scaleX, scaleY, tc.refW, tc.refH)

			if !bytes.Equal(got.Pix, want.Pix) {
				for y := range tc.h {
					for x := range tc.w {
						if got.NRGBAAt(x, y) != want.NRGBAAt(x, y) {
							t.Fatalf("pixel (%d,%d) mismatch: got %+v, want %+v", x, y, got.NRGBAAt(x, y), want.NRGBAAt(x, y))
						}
					}
				}
			}
		})
	}
}
