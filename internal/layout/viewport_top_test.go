package layout

import (
	"reflect"
	"testing"
)

// Inside a host's page container, fixed boxes are placed against the viewport
// that starts below the host's toolbar.
func TestViewportTopOffsetsFixedBoxes(t *testing.T) {
	t.Parallel()

	ops := func(container, fixed string) *Result {
		return layoutHTMLWithHeight(t, `<body style="margin:0"><div `+container+`><div style="position:fixed;left:0;`+
			fixed+`;width:10pt;background:#ff0000"></div></div></body>`, 600)
	}

	// 40px is 30pt.
	for name, c := range map[string][2]string{
		"top":            {"top:5pt;height:10pt", "top:35pt;height:10pt"},
		"top and bottom": {"top:0;bottom:0", "top:30pt;bottom:0"},
		"bottom only":    {"bottom:0;height:10pt", "bottom:0;height:10pt"},
	} {
		got := ops(`data-bl-viewport-top="40"`, c[0])
		want := ops("", c[1])

		if !reflect.DeepEqual(got.Ops, want.Ops) {
			t.Errorf("%s: ops = %+v, want %+v", name, got.Ops, want.Ops)
		}
	}
}
