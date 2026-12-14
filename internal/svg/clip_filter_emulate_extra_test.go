package svg

import "testing"

// A clipPath transform moves the clip, and clipPathUnits objectBoundingBox
// scales it onto the clipped shape's box.
func TestClipPathTransformAndBoundingBoxUnits(t *testing.T) {
	t.Parallel()

	moved := paintExtRaster(t, "clip_transform",
		`<defs><clipPath id="c" transform="translate(60 0)"><circle cx="20" cy="40" r="15"/></clipPath></defs>`+
			`<rect x="0" y="0" width="120" height="80" fill="#ff0000" clip-path="url(#c)"/>`)

	if paintExtPainted(moved, 20, 40) || !paintExtPainted(moved, 80, 40) {
		t.Error("translated clip should paint at the shifted center only")
	}

	units := paintExtRaster(t, "clip_units",
		`<defs><clipPath id="c" clipPathUnits="objectBoundingBox"><circle cx="0.5" cy="0.5" r="0.25"/></clipPath></defs>`+
			`<rect x="20" y="10" width="80" height="40" fill="#ff0000" clip-path="url(#c)"/>`)

	if !paintExtPainted(units, 60, 30) || !paintExtPainted(units, 75, 30) || paintExtPainted(units, 85, 30) {
		t.Error("bounding-box clip should be an ellipse of radii 20 by 10 around (60,30)")
	}
}

// A feComposite in SourceGraphic after one feFlood keeps the flood inside the
// shape, and a point light falls off with distance.
func TestFloodCompositeInAndPointLight(t *testing.T) {
	t.Parallel()

	flood := paintExtRaster(t, "flood_in",
		`<filter id="f"><feFlood flood-color="#0000ff"/><feComposite operator="in" in2="SourceGraphic"/></filter>`+
			`<rect x="20" y="20" width="40" height="30" fill="#00ff00" filter="url(#f)"/>`)

	if !blueish(flood, 40, 35) || paintExtPainted(flood, 10, 10) {
		t.Error("flood should be blue inside the rect and absent outside it")
	}

	light := paintExtRaster(t, "point_light",
		`<filter id="f"><feDiffuseLighting lighting-color="#ffffff"><fePointLight x="20" y="20" z="30"/></feDiffuseLighting></filter>`+
			`<rect x="0" y="0" width="120" height="80" fill="#ffffff" filter="url(#f)"/>`)

	near, far := paintExtAt(light, 20, 20), paintExtAt(light, 110, 70)
	if int(near.R) < int(far.R)+40 {
		t.Errorf("point light near %v should be well above far %v", near, far)
	}
}
