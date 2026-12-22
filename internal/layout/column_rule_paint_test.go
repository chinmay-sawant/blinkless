package layout

import (
	"testing"
)

// columnRulePaint lays out a two-column box with decl and returns the vertical
// line ops, which are the column rule strokes.
func columnRulePaint(t *testing.T, decl string) []Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="width:220px;column-count:2;column-gap:20px;`+
		decl+`">a<br>b<br>c<br>d</div></body></html>`)

	var out []Op

	for _, op := range res.Ops {
		if op.Kind == OpLine && op.W == 0 && op.H > 0 {
			out = append(out, op)
		}
	}

	return out
}

func TestColumnRuleColor(t *testing.T) {
	t.Parallel()

	red := [3]float64{1, 0, 0}
	blue := [3]float64{0, 0, 1}

	cases := []struct {
		name, decl string
		want       [3]float64
		alpha      float64 // 0 means opaque
	}{
		{"named", "column-rule:2px solid red", red, 0},
		{"any order", "column-rule:red 2px solid", red, 0},
		{"rgb with spaces", "column-rule:2px solid rgb(255, 0, 0)", red, 0},
		{"rgb space syntax", "column-rule:2px solid rgb(255 0 0)", red, 0},
		{"hsl with spaces", "column-rule:2px solid hsl(0, 100%, 50%)", red, 0},
		{"rgba alpha", "column-rule:2px solid rgba(255, 0, 0, 0.5)", red, 0.5},
		{"longhand alpha", "column-rule-style:solid;column-rule-color:rgba(255,0,0,0.5)", red, 0.5},
		{"currentcolor default", "color:blue;column-rule:2px solid", blue, 0},
		{"currentcolor alpha", "color:rgba(0,0,255,0.5);column-rule:2px solid currentColor", blue, 0.5},
		{"later shorthand resets color", "color:blue;column-rule-color:red;column-rule:2px solid", blue, 0},
		{"later longhand wins", "column-rule:2px solid blue;column-rule-color:red", red, 0},
		{"var", "--c:red;column-rule:2px solid var(--c)", red, 0},
		{"rule shorthand", "rule:2px solid rgb(255, 0, 0)", red, 0},
	}
	for _, tc := range cases {
		ops := columnRulePaint(t, tc.decl)
		if len(ops) != 1 {
			t.Errorf("%s: %d rule strokes, want 1", tc.name, len(ops))

			continue
		}

		if got := [3]float64{ops[0].R, ops[0].G, ops[0].B}; got != tc.want {
			t.Errorf("%s: color %v, want %v", tc.name, got, tc.want)
		}

		alpha := ops[0].Alpha
		if alpha >= 1 {
			alpha = 0
		}

		if diff := alpha - tc.alpha; diff > 0.01 || diff < -0.01 {
			t.Errorf("%s: alpha %v, want %v", tc.name, ops[0].Alpha, tc.alpha)
		}
	}

	if ops := columnRulePaint(t, "column-rule:2px solid transparent"); len(ops) != 0 {
		t.Errorf("transparent: %d strokes, want 0", len(ops))
	}
}

func TestColumnRuleLineStyles(t *testing.T) {
	t.Parallel()

	red := [3]float64{1, 0, 0}
	dark := [3]float64{2.0 / 3, 0, 0}

	cases := []struct {
		style       string
		left, right [3]float64
		width       float64
	}{
		{"double", red, red, 3},
		{"groove", dark, red, 4.5},
		{"ridge", red, dark, 4.5},
		{"inset", red, dark, 4.5},
		{"outset", dark, red, 4.5},
	}
	for _, tc := range cases {
		for _, decl := range []string{
			"column-rule:12px " + tc.style + " red",
			"column-rule-width:12px;column-rule-color:red;column-rule-style:" + tc.style,
		} {
			ops := columnRulePaint(t, decl)
			if len(ops) != 2 {
				t.Errorf("%s: %d strokes, want 2", decl, len(ops))

				continue
			}

			for i, want := range [][3]float64{tc.left, tc.right} {
				got := [3]float64{ops[i].R, ops[i].G, ops[i].B}
				for c := range got {
					if d := got[c] - want[c]; d > 0.01 || d < -0.01 {
						t.Errorf("%s stroke %d: color %v, want %v", decl, i, got, want)
					}
				}

				if d := ops[i].Width - tc.width; d > 0.01 || d < -0.01 {
					t.Errorf("%s stroke %d: width %v, want %v", decl, i, ops[i].Width, tc.width)
				}
			}
		}
	}

	if ops := columnRulePaint(t, "column-rule:2px hidden red"); len(ops) != 0 {
		t.Errorf("hidden: %d strokes, want 0", len(ops))
	}
}

// TestRowRuleDoubleStyle: grid row rules share the column rule line styles.
func TestRowRuleDoubleStyle(t *testing.T) {
	t.Parallel()

	for _, decl := range []string{
		"row-rule:12px double red",
		"rule:12px double rgb(255, 0, 0)",
		"row-rule-width:12px;row-rule-color:red;row-rule-style:double",
	} {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="display:grid;row-gap:20px;`+decl+
			`"><div>a</div><div>b</div></div></body></html>`)

		var strokes []Op

		for _, op := range res.Ops {
			if op.Kind == OpLine && op.H == 0 && op.W > 0 {
				strokes = append(strokes, op)
			}
		}

		if len(strokes) != 2 || strokes[0].R != 1 || strokes[0].G != 0 || strokes[0].Width != 3 {
			t.Errorf("%s: strokes %+v, want two red 3pt lines", decl, strokes)
		}
	}
}

// TestColumnRuleEndsNotProjected: the painters draw lines with square caps,
// so a solid rule must pull its path in by half its width at both ends.
func TestColumnRuleEndsNotProjected(t *testing.T) {
	t.Parallel()

	ops := columnRulePaint(t, "column-rule:8px solid red")
	if len(ops) != 1 {
		t.Fatalf("%d strokes, want 1", len(ops))
	}

	op := ops[0]
	_, y, _, h, width := op.PaintLineGeometry()

	if y-width/2 != op.Y || h+width != op.H {
		t.Fatalf("painted span %v..%v, want the column %v..%v", y-width/2, y+h+width/2, op.Y, op.Y+op.H)
	}
}
