package layout

import (
	"math"
	"strings"
	"testing"
)

const verticalFloatCSS = `body { margin: 0; font-size: 12pt; }
div.v { writing-mode: vertical-rl; width: 225pt; height: 165pt; }
span.f { width: 45pt; height: 60pt; background: #8cf; }`

const verticalFloatText = `alpha beta gamma delta epsilon zeta eta theta iota kappa ` +
	`lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega`

// Columns beside a float are shorter: they start below a float:left and stop
// above a float:right. Columns past the float take the whole height.
func TestVerticalColumnsFlowBesideFloats(t *testing.T) {
	t.Parallel()

	for side, wantY := range map[string][2]float64{"left": {60, 0}, "right": {0, 105}} {
		src := `<html><body><div class="v"><span class="f" style="float:` + side + `"></span>` +
			verticalFloatText + `</div></body></html>`
		ops := layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops

		var float Op

		for _, op := range ops {
			if op.Kind == OpFillRect && op.W == 45 {
				float = op
			}
		}

		if float.X != 180 || float.Y != wantY[1] {
			t.Fatalf("%s: float at (%.1f, %.1f), want (180, %.0f)", side, float.X, float.Y, wantY[1])
		}

		beside, past := 0, 0

		for _, op := range ops {
			if op.Kind != OpText {
				continue
			}

			switch {
			case op.X >= float.X:
				beside++

				if math.Abs(op.Y-wantY[0]) > 0.01 || op.Y+op.W > wantY[0]+105.01 {
					t.Errorf("%s: column beside float runs %.1f to %.1f", side, op.Y, op.Y+op.W)
				}
			case op.Y == 0 && op.W > 105:
				past++
			}
		}

		if beside < 2 || past < 1 {
			t.Errorf("%s: %d columns beside the float, %d long ones past it", side, beside, past)
		}
	}
}

// A float after some text starts on that text's column when it fits after it.
func TestVerticalFloatMidText(t *testing.T) {
	t.Parallel()

	src := `<html><body><div class="v">alpha <span class="f" style="float:left"></span>` +
		verticalFloatText + `</div></body></html>`

	for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
		if op.Kind == OpText && strings.HasPrefix(op.Text, "alpha") {
			if op.Y != 60 || op.X < 180 {
				t.Fatalf("first column at (%.1f, %.1f), want below the float", op.X, op.Y)
			}

			return
		}
	}

	t.Fatal("no first column")
}

// A form control sits in the column between the words around it. A text field
// is turned: its authored height runs down the column and its value reads down.
func TestVerticalColumnsHoldFormControls(t *testing.T) {
	t.Parallel()

	for _, control := range []string{
		`<input value="Name" style="width:15pt;height:60pt">`,
		`<button>Name</button>`,
		`<select><option>Name</option></select>`,
		`<textarea>Name</textarea>`,
	} {
		src := `<html><body><div class="v">ab ` + control + ` cd</div></body></html>`
		text := map[string]Op{}

		for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
			if op.Kind == OpText {
				text[strings.TrimSpace(op.Text)] = op
			}
		}

		first, value, last := text["ab"], text["Name"], text["cd"]
		if value.RotateDeg != -90 || math.Abs(value.X-first.X) > 12 ||
			value.Y <= first.Y || last.Y <= value.Y || math.Abs(last.X-first.X) > 0.01 {
			t.Errorf("%s: ab %.1f,%.1f value %.1f,%.1f turn %.0f cd %.1f,%.1f", control,
				first.X, first.Y, value.X, value.Y, value.RotateDeg, last.X, last.Y)
		}
	}
}

// Progress bars run down the column, at their default size too.
func TestVerticalProgressRunsDownTheColumn(t *testing.T) {
	t.Parallel()

	src := `<html><body><div class="v">ab <progress value="1"></progress> cd</div></body></html>`

	for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
		// The indicator is the only green fill.
		if op.Kind == OpFillRect && op.G > 0.4 && op.R == 0 {
			if op.H < 100 || op.W > 10 {
				t.Fatalf("progress indicator W=%.1f H=%.1f, want it down the column", op.W, op.H)
			}

			return
		}
	}

	t.Fatal("progress painted no indicator")
}

// sideways-lr reads upwards, so its text field is turned the other way.
func TestSidewaysLRControlReadsUpwards(t *testing.T) {
	t.Parallel()

	src := `<html><body><div class="v" style="writing-mode:sideways-lr">ab ` +
		`<input value="Name" style="width:15pt;height:60pt"> cd</div></body></html>`
	text := map[string]Op{}

	for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
		if op.Kind == OpText {
			text[strings.TrimSpace(op.Text)] = op
		}
	}

	first, value, last := text["ab"], text["Name"], text["cd"]
	if value.RotateDeg != 90 || value.Y >= first.Y || last.Y >= value.Y {
		t.Errorf("ab y=%.1f value y=%.1f turn %.0f cd y=%.1f", first.Y, value.Y, value.RotateDeg, last.Y)
	}
}
