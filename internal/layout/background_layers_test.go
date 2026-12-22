package layout

import "testing"

// Each background layer keeps its own repeat and position, from the shorthand
// and from comma lists in the longhands.
func TestBackgroundLayerRepeatAndPosition(t *testing.T) {
	t.Parallel()

	const (
		red  = "linear-gradient(red,red)"
		blue = "linear-gradient(blue,blue)"
	)

	cases := map[string]string{
		"shorthand": "background:" + red + " left top/20px 20px no-repeat," + blue + " right bottom/20px 20px no-repeat",
		"longhands": "background-image:" + red + "," + blue + ";background-size:20px 20px;" +
			"background-repeat:no-repeat,no-repeat;background-position:left top,right bottom",
		"axis longhands": "background-image:" + red + "," + blue + ";background-size:20px 20px;" +
			"background-repeat:no-repeat;background-position-x:left,right;background-position-y:top,bottom",
	}

	for name, style := range cases {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="width:200px;height:100px;`+style+`"></div></body></html>`)
		images := opsOfKind(res, OpImage)

		if len(images) != 2 {
			t.Errorf("%s: %d tiles, want 2", name, len(images))

			continue
		}

		// Layers paint bottom up: blue at the bottom right, then red at the top left.
		if images[0].X != 135 || images[0].Y != 60 || images[1].X != 0 || images[1].Y != 0 {
			t.Errorf("%s: tiles at (%v,%v) and (%v,%v), want (135,60) and (0,0)",
				name, images[0].X, images[0].Y, images[1].X, images[1].Y)
		}
	}
}
