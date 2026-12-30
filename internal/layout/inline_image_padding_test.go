package layout

import "testing"

// TestInlineImagePadding: the padding of an image in a line is empty room
// around the bitmap, as it is for an image that is a block.
func TestInlineImagePadding(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, img  string
		x, y, w, h float64
	}{
		{"attributes", `width="272" height="92" style="padding: 28px 0 14px"`, 0, 28, 272, 92},
		{"style", `style="width: 100px; height: 50px; padding: 10px 20px 30px 40px"`, 40, 10, 100, 50},
		{"natural size", `style="padding: 5px"`, 5, 5, 40, 20},
		{"with a border", `style="padding: 5px; border: 2px solid red"`, 7, 7, 40, 20},
		{"transparent border", `style="padding: 5px; border: 2px solid transparent"`, 7, 7, 40, 20},
		{"block", `style="display: block; padding: 5px"`, 5, 5, 40, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res, err := Layout(mustParse(t, `<html><body style="margin: 0"><div><img src="a.png" `+tc.img+`></div></body></html>`),
				Options{Width: 500, Height: 800, Images: func(string) ([]byte, error) { return tinyPNG(40, 20), nil }})
			if err != nil {
				t.Fatal(err)
			}

			ops := opsOfKind(res, OpImage)
			if len(ops) != 1 {
				t.Fatalf("%d images", len(ops))
			}

			if op := ops[0]; !near(op.X, tc.x*pt) || !near(op.Y, tc.y*pt) || !near(op.W, tc.w*pt) || !near(op.H, tc.h*pt) {
				t.Errorf("image at %.1f, %.1f of %.1f by %.1f px, want %.0f, %.0f of %.0f by %.0f",
					op.X/pt, op.Y/pt, op.W/pt, op.H/pt, tc.x, tc.y, tc.w, tc.h)
			}
		})
	}
}
