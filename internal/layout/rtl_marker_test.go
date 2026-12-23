package layout

import (
	"slices"
	"testing"
)

// Chrome resolves a marker in its list item's direction, so a right-to-left
// item shows ".1", and marker-side or a left-to-right item do not flip it.
func TestRTLListMarkerSuffixSitsLeft(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body>`+
		`<ol dir="rtl"><li>a</li></ol>`+
		`<ol dir="rtl" type="a"><li>a</li></ol>`+
		`<ol dir="rtl" type="I" start="3"><li>a</li></ol>`+
		`<ol dir="rtl" start="-2"><li>a</li></ol>`+
		`<ol style="direction:rtl;list-style-position:inside"><li>a</li></ol>`+
		`<ul dir="rtl"><li>a</li></ul>`+
		`<ol dir="rtl"><li dir="ltr">a</li></ol>`+
		`</body>`)

	var got []string

	for _, op := range res.Ops {
		if op.Kind == OpBullet {
			got = append(got, op.Text)
		}
	}

	want := []string{".1", ".a", ".III", ".2-", ".1", bulletDisc, "1."}
	if !slices.Equal(got, want) {
		t.Fatalf("markers = %q, want %q", got, want)
	}
}
