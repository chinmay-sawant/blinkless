package layout

import "testing"

// Colors and sizes are Chrome's, read from a headless screenshot.
func TestHRMatchesChrome(t *testing.T) {
	cases := []struct {
		name, hr    string
		height      float64 // CSS px
		top, bottom int     // 0xRRGGBB
	}{
		{"default", `<hr>`, 2, 0x9a9a9a, 0xeeeeee},
		{"css color keeps shade", `<hr style="color:red">`, 2, 0x9a9a9a, 0xeeeeee},
		{"solid uses color", `<hr style="color:red;border-style:solid">`, 2, 0xff0000, 0xff0000},
		{"border-color", `<hr style="border-color:red">`, 2, 0xab0000, 0xff0000},
		{"inset shorthand", `<hr style="border:1px inset gray">`, 2, 0x2c2c2c, 0x808080},
		{"border-top", `<hr style="border-top:1px solid">`, 2, 0x808080, 0xeeeeee},
		{"height", `<hr style="height:8px">`, 10, 0x9a9a9a, 0xeeeeee},
		{"color attribute", `<hr color="red">`, 2, 0xff0000, 0xff0000},
		{"noshade", `<hr noshade>`, 2, 0x808080, 0x808080},
		{"size", `<hr size="8">`, 8, 0x9a9a9a, 0xeeeeee},
		{"border none", `<hr style="border:none;border-top:1px solid red">`, 1, 0xff0000, 0xff0000},
		{"size one", `<hr size="1">`, 1, 0x9a9a9a, 0x9a9a9a},
	}

	for _, tc := range cases {
		// The marker below the rule shows how tall the rule is.
		res := layoutHTML(t, `<html><body style="margin:0">`+tc.hr+`<div style="height:1px;background:#123456"></div></body></html>`)

		var marker float64
		var first, last int

		found := false
		for _, op := range res.Ops {
			if op.Kind == OpFillRect && near(op.H, 0.75) {
				marker = op.Y
			}

			if op.Kind != OpLine || op.W <= 0 || op.Width <= 0 {
				continue
			}

			rgb := int(op.R*255+0.5)<<16 | int(op.G*255+0.5)<<8 | int(op.B*255+0.5)
			if !found {
				first, found = rgb, true
			}

			last = rgb
		}

		// Both margins are 0.5em of a 12pt font.
		height := marker - 12

		if !found || !near(height, tc.height*0.75) || first != tc.top || last != tc.bottom {
			t.Errorf("%s: height %.3f colors %06x %06x, want %.3f %06x %06x",
				tc.name, height, first, last, tc.height*0.75, tc.top, tc.bottom)
		}
	}
}
