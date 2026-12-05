package css

import "testing"

func TestParseColorSpaceSyntax(t *testing.T) {
	t.Parallel()

	type want struct {
		r, g, b int
		a       float64
	}

	cases := map[string]want{
		"rgb(0 255 0)":               {0, 255, 0, 1},
		"RGB(0 255 0)":               {0, 255, 0, 1},
		"rgb(0 255 0 / 50%)":         {0, 255, 0, 0.5},
		"rgb(0 255 0/.25)":           {0, 255, 0, 0.25},
		"rgba(255 0 0 / 0.5)":        {255, 0, 0, 0.5},
		"rgb(100% 0% 0%)":            {255, 0, 0, 1},
		"rgb(none 128 none / none)":  {0, 128, 0, 0},
		"hsl(120 100% 50%)":          {0, 255, 0, 1},
		"hsl(120deg 100% 50% / 50%)": {0, 255, 0, 0.5},
		"hsla(240 100% 50% / .5)":    {0, 0, 255, 0.5},
		"hsl(0 100 50)":              {255, 0, 0, 1},
		"  rgb( 0   255   0  /  1 )": {0, 255, 0, 1},
		// The comma forms read as before.
		"rgb(0, 255, 0)":                                 {0, 255, 0, 1},
		"rgba(0, 255, 0, 0.5)":                           {0, 255, 0, 0.5},
		"hsl(120, 100%, 50%)":                            {0, 255, 0, 1},
		"hsla(120,100%,50%,.5)":                          {0, 255, 0, 0.5},
		"color-mix(in srgb, rgb(0 255 0), rgb(0 255 0))": {0, 255, 0, 1},
	}

	for in, w := range cases {
		r, g, b, a, ok := ParseColor(in)
		if !ok || r != w.r || g != w.g || b != w.b || a < w.a-0.003 || a > w.a+0.003 {
			t.Errorf("ParseColor(%q) = %d %d %d %.3f ok=%v, want %+v", in, r, g, b, a, ok, w)
		}

		if _, _, wideOK := ParseColorWide(in); !wideOK {
			t.Errorf("ParseColorWide(%q) rejected a value ParseColor reads", in)
		}
	}

	for _, bad := range []string{
		"rgb(0 255)", "rgb(0 255 0 0)", "rgb(0, 255 0)", "rgb(0 255 0 / )", "rgb(0 255 0 / 1 / 1)",
		"rgb(0 255 0) x", "hsl(120 100% 50% /)", "hsl(120%, 100% 50%)", "rgb(a b c)", "rgb(0 255 0, 1)",
	} {
		if _, _, _, _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) accepted an invalid color", bad)
		}
	}
}
