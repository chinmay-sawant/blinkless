package layout

import (
	"strings"
	"testing"
)

// -webkit-mask-box-image keeps the frame's center, as Chrome does. Its -slice
// longhand and mask-border keep it only with fill written.
func TestWebkitMaskBoxImageShorthandFills(t *testing.T) {
	t.Parallel()

	const frame = "url(a.png) 4 / 12px"

	for name, testCase := range map[string]struct {
		decls []string
		fill  bool
	}{
		"webkit shorthand":      {[]string{"-webkit-mask-box-image", frame}, true},
		"webkit no slice":       {[]string{"-webkit-mask-box-image", "url(a.png)"}, true},
		"webkit explicit fill":  {[]string{"-webkit-mask-box-image", "url(a.png) 4 fill / 12px"}, true},
		"mask-border":           {[]string{"mask-border", frame}, false},
		"webkit slice longhand": {[]string{"-webkit-mask-box-image-slice", "4"}, false},
		"later longhand wins": {[]string{
			"-webkit-mask-box-image", frame, "-webkit-mask-box-image-slice", "4",
		}, false},
		"later shorthand wins": {[]string{
			"-webkit-mask-box-image-slice", "4", "-webkit-mask-box-image", frame,
		}, true},
		"later canonical wins": {[]string{"-webkit-mask-box-image", frame, "mask-border", frame}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wins := map[string]cascadeWin{}
			for i := 0; i < len(testCase.decls); i += 2 {
				applyCascadeDeclaration(wins, testCase.decls[i], testCase.decls[i+1], 0, 0, 0, i+1, 0, false)
			}

			slice := wins[maskBorderSliceProperty].value
			if got := strings.Contains(slice, maskBorderFillKeyword); got != testCase.fill {
				t.Errorf("slice = %q, want fill %v", slice, testCase.fill)
			}
		})
	}
}

// Behind var() the shorthand is parsed after substitution, and a fill carried
// by the variable must not make it invalid.
func TestWebkitMaskBoxImageFillsAfterVar(t *testing.T) {
	t.Parallel()

	for _, resolved := range []string{"url(a.png) 4 / 12px", "url(a.png) 4 fill / 12px"} {
		values, ok := parseMaskBorderShorthand(webkitMaskBoxImageValue(resolved))
		if !ok || values.slice != "4 fill" {
			t.Errorf("%q: slice = %q, ok %v, want 4 fill", resolved, values.slice, ok)
		}
	}
}
