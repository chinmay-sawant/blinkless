package layout

import "testing"

func TestBdoOverridesByDir(t *testing.T) {
	t.Parallel()

	for body, want := range map[string]string{
		`<bdo dir="rtl">abc (1)</bdo>`: "(1) cba",
		// The shaper turns Hebrew around again, so this paints in logical order.
		"<bdo dir=\"ltr\">\u05d0\u05d1</bdo>": "\u05d1\u05d0",
		// Author CSS still beats the element's default.
		`<bdo dir="rtl" style="unicode-bidi:normal">abc</bdo>`: "abc",
	} {
		res := layoutHTML(t, `<body style="margin:0"><div>`+body+`</div>`)

		if got := paintedText(res); got != want {
			t.Errorf("%s painted %q, want %q", body, got, want)
		}
	}
}
