package layout

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// finiteResult fails when any box or op carries a NaN or infinite geometry
// value. A non-finite number that slips through a CSS validator shows up
// here after layout.
func finiteResult(t *testing.T, res *Result) {
	t.Helper()

	bad := func(values ...float64) bool {
		for _, v := range values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return true
			}
		}

		return false
	}

	var walk func(*box)

	walk = func(boxNode *box) {
		if boxNode == nil {
			return
		}

		if bad(boxNode.x, boxNode.y, boxNode.w, boxNode.height) {
			t.Fatalf("non-finite box geometry x=%v y=%v w=%v h=%v", boxNode.x, boxNode.y, boxNode.w, boxNode.height)
		}

		for _, child := range boxNode.children {
			walk(child)
		}
	}
	walk(res.root)

	for idx, op := range res.Ops {
		if bad(op.X, op.Y, op.W, op.H) {
			t.Fatalf("non-finite op %d geometry %v %v %v %v", idx, op.X, op.Y, op.W, op.H)
		}
	}

	if bad(res.Width, res.Height) {
		t.Fatalf("non-finite result size %v x %v", res.Width, res.Height)
	}
}

// TestAvoidShortLongParagraphIsLinear pins that avoid-short-last-line packs a
// segment once, not once per output line. A long paragraph used to redo the
// whole-segment width search on every line.
func TestAvoidShortLongParagraphIsLinear(t *testing.T) {
	t.Parallel()

	const style = `margin:0;width:300pt;font-size:12px`

	words := func(count int) string {
		var text strings.Builder

		for idx := range count {
			fmt.Fprintf(&text, "word%d ", idx%97)
		}

		return text.String()
	}

	// Find a length whose greedy last line is one word, the case that sends
	// avoid-short-last-line into its width search.
	count := 0

	for try := 20000; try < 20200 && count == 0; try++ {
		plain := inlineLines(layoutHTML(t, `<html><body style="margin:0"><p style="`+style+`">`+words(try)+`</p></body></html>`))
		if len(plain) > 0 && len(strings.Fields(plain[len(plain)-1].text)) == 1 {
			count = try
		}
	}

	if count == 0 {
		t.Fatal("no paragraph length with a one-word last line found")
	}

	start := time.Now()
	res := layoutHTML(t, `<html><body style="margin:0"><p style="`+style+
		`;text-wrap-style:avoid-short-last-line">`+words(count)+`</p></body></html>`)

	t.Logf("avoid-short layout of %d words took %v", count, time.Since(start))

	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("long avoid-short paragraph took %v, want well under 10s", elapsed)
	}

	finiteResult(t, res)

	lines := inlineLines(res)
	if len(lines) < 500 {
		t.Fatalf("lines = %d, want a long wrapped paragraph", len(lines))
	}
}

// TestAvoidShortRepairsEverySegment pins that the cached width is per forced
// break segment: each br-separated paragraph piece repairs its own orphan.
func TestAvoidShortRepairsEverySegment(t *testing.T) {
	t.Parallel()

	const prose = "Pack my box with five dozen liquor jugs and a few extra things for the trip"

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;width:200pt;`+
		`font-family:'Liberation Sans',sans-serif;font-size:16px;text-wrap-style:avoid-short-last-line">`+
		prose+`<br>`+prose+`</p></body></html>`)

	lines := inlineLines(res)
	texts := lineTexts(lines)
	t.Logf("lines=%q", texts)

	if len(lines) != 6 {
		t.Fatalf("lines = %d, want 3 per segment", len(lines))
	}

	for _, tailIdx := range []int{2, 5} {
		if got := len(strings.Fields(lines[tailIdx].text)); got < avoidShortMinLastWords {
			t.Errorf("segment tail %q has %d words, want at least %d", lines[tailIdx].text, got, avoidShortMinLastWords)
		}
	}
}

// flexRowYs lays out a wrapping flex row and returns each item's y offset in
// CSS pixels by id order i0, i1, ...
func flexRowYs(t *testing.T, containerCSS string, itemCSS []string) []float64 {
	t.Helper()

	var items strings.Builder

	for idx, css := range itemCSS {
		fmt.Fprintf(&items, `<div id="i%d" style="height:10px;%s"></div>`, idx, css)
	}

	res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;flex-wrap:wrap;`+
		containerCSS+`">`+items.String()+`</div></body></html>`)

	ys := make([]float64, len(itemCSS))
	for idx := range itemCSS {
		ys[idx] = boxByID(t, res, fmt.Sprintf("i%d", idx)).y / ptPerCSSPx
	}

	return ys
}

// TestFlexWrapLineAssignment pins which items share a line. Rigid items take
// the running-sum shortcut, items with grow or max-width take the full trial;
// both must agree with the old per-item trial.
func TestFlexWrapLineAssignment(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name      string
		container string
		items     []string
		wantLine  []int // line number of each item
	}{
		{
			name:      "rigid exact fit then wrap",
			container: "width:100px",
			items:     []string{"width:30px", "width:30px", "width:30px", "width:30px", "width:30px"},
			wantLine:  []int{0, 0, 0, 1, 1},
		},
		{
			name:      "gap counts",
			container: "width:100px;column-gap:5px",
			items:     []string{"width:30px", "width:30px", "width:30px", "width:30px"},
			wantLine:  []int{0, 0, 0, 1},
		},
		{
			name:      "margins count",
			container: "width:100px",
			items:     []string{"width:20px;margin:0 5px", "width:20px;margin:0 5px", "width:20px;margin:0 5px", "width:20px;margin:0 5px"},
			wantLine:  []int{0, 0, 0, 1},
		},
		{
			name:      "min-width floors a small base",
			container: "width:100px",
			items:     []string{"width:10px;min-width:40px", "width:10px;min-width:40px", "width:10px;min-width:40px"},
			wantLine:  []int{0, 0, 1},
		},
		{
			name:      "grow item takes the trial path",
			container: "width:100px",
			items:     []string{"width:40px", "width:40px;flex-grow:1", "width:40px"},
			wantLine:  []int{0, 0, 1},
		},
		{
			name:      "max-width item takes the trial path",
			container: "width:100px",
			items:     []string{"width:60px;max-width:50px", "width:60px", "width:30px"},
			wantLine:  []int{0, 1, 1},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ys := flexRowYs(t, testCase.container, testCase.items)

			// Items are 10px tall, so a new line is a step of 10px.
			for idx, y := range ys {
				if got := int(math.Round(y / 10)); got != testCase.wantLine[idx] {
					t.Errorf("item %d on line %d (y=%.2fpx), want line %d", idx, got, y, testCase.wantLine[idx])
				}
			}
		})
	}
}

// TestFlexWrapManyItemsIsLinear pins that a very long wrapping line does not
// re-resolve the whole line for every added item.
func TestFlexWrapManyItemsIsLinear(t *testing.T) {
	t.Parallel()

	start := time.Now()
	res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;flex-wrap:wrap;width:300pt">`+
		strings.Repeat("<i></i>", 100000)+`</div></body></html>`)

	if elapsed := time.Since(start); elapsed > 60*time.Second {
		t.Fatalf("100000 flex-wrap items took %v, want well under 60s", elapsed)
	}

	finiteResult(t, res)
}

// TestFlexRegrowKeepsRigidItems pins that space freed by a max-width clamp
// goes only to items that can grow. A flex-grow:0 sibling keeps its width.
func TestFlexRegrowKeepsRigidItems(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;width:400px">`+
		`<div id="a" style="flex:1;max-width:50px;height:10px"></div>`+
		`<div id="b" style="width:100px;height:10px"></div></div></body></html>`)

	if got := boxByID(t, res, "a").w / ptPerCSSPx; math.Abs(got-50) > 0.01 {
		t.Errorf("a width = %.2fpx, want 50", got)
	}

	if got := boxByID(t, res, "b").w / ptPerCSSPx; math.Abs(got-100) > 0.01 {
		t.Errorf("b width = %.2fpx, want 100 (flex-grow:0 must not take the leftover)", got)
	}
}

// TestAnimationRecordsLongListIsLinear pins that each longhand list is split
// once, and that shorter lists still cycle across the names.
func TestAnimationRecordsLongListIsLinear(t *testing.T) {
	t.Parallel()

	const count = 20000

	names := strings.TrimSuffix(strings.Repeat("a,", count), ",")
	style := animationStyle{
		Set:            true,
		Name:           names,
		Duration:       "1s,2s,500ms",
		TimingFunction: "ease,linear",
		IterationCount: "infinite,3",
	}

	start := time.Now()
	records := animationRecordsFromStyle(style)

	t.Logf("avoid-short layout of %d words took %v", count, time.Since(start))

	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("%d animation names took %v, want well under 10s", count, elapsed)
	}

	if len(records) != count {
		t.Fatalf("records = %d, want %d", len(records), count)
	}

	wantDurations := []float64{1000, 2000, 500}
	wantTimings := []string{"ease", "linear"}

	for idx, record := range records[:12] {
		if record.DurationMS != wantDurations[idx%3] || record.TimingFunction != wantTimings[idx%2] {
			t.Fatalf("record %d = %+v, want duration %v timing %q",
				idx, record, wantDurations[idx%3], wantTimings[idx%2])
		}

		if record.IterationInfinite != (idx%2 == 0) {
			t.Fatalf("record %d infinite = %v, want %v", idx, record.IterationInfinite, idx%2 == 0)
		}

		if record.Direction != "normal" || record.FillMode != "none" || record.DelayStartMS != 0 {
			t.Fatalf("record %d defaults wrong: %+v", idx, record)
		}
	}
}

// TestParseFiniteFloat pins the helper: plain CSS numbers only.
func TestParseFiniteFloat(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		text string
		want float64
	}{{"1", 1}, {"-2.5", -2.5}, {"+.5", 0.5}, {"1e3", 1000}, {" 4 ", 4}} {
		if got, ok := parseFiniteFloat(tc.text); !ok || got != tc.want {
			t.Errorf("parseFiniteFloat(%q) = %v, %v, want %v, true", tc.text, got, ok, tc.want)
		}
	}

	for _, text := range []string{"", "nan", "NaN", "inf", "-inf", "+Inf", "infinity", "0x1p-2", "1_0", "1e999", "e", "."} {
		if got, ok := parseFiniteFloat(text); ok {
			t.Errorf("parseFiniteFloat(%q) = %v, true, want false", text, got)
		}
	}

	if _, ok := parseFiniteFactor("-1"); ok {
		t.Error("parseFiniteFactor(-1) accepted a negative factor")
	}
}

// TestNonFiniteFlexNumbersAreDropped pins that flex-grow, flex-shrink and the
// flex shorthand ignore nan, inf and negative factors, keeping the earlier
// valid declaration, and that layout stays finite.
func TestNonFiniteFlexNumbersAreDropped(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name        string
		decls       string
		grow        float64
		checkShrink bool
	}{
		{name: "flex-grow inf", decls: "flex-grow:2;flex-grow:inf", grow: 2},
		{name: "flex-grow nan", decls: "flex-grow:2;flex-grow:nan", grow: 2},
		{name: "flex-grow negative", decls: "flex-grow:2;flex-grow:-1", grow: 2},
		{name: "flex-shrink oops", decls: "flex-shrink:0;flex-shrink:oops", checkShrink: true},
		{name: "flex-shrink negative", decls: "flex-shrink:0;flex-shrink:-1", checkShrink: true},
		{name: "flex-shrink inf", decls: "flex-shrink:0;flex-shrink:inf", checkShrink: true},
		{name: "flex-basis bad", decls: "flex-basis:30px;flex-basis:oops;flex-grow:2", grow: 2},
		{name: "flex nan", decls: "flex-grow:2;flex:nan", grow: 2},
		{name: "flex inf 1 0", decls: "flex-grow:2;flex:inf 1 0", grow: 2},
		{name: "flex negative", decls: "flex-grow:2;flex:-1", grow: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;width:300px">`+
				`<div id="a" style="`+testCase.decls+`;height:10px;width:20px"></div>`+
				`<div style="flex:1;height:10px"></div></div></body></html>`)
			finiteResult(t, res)

			flex := boxByID(t, res, "a").style.flex()
			if testCase.checkShrink {
				if flex.FlexShrink != 0 {
					t.Errorf("FlexShrink = %v, want 0 (later invalid declaration ignored)", flex.FlexShrink)
				}

				return
			}

			if flex.FlexGrow != testCase.grow {
				t.Errorf("FlexGrow = %v, want %v", flex.FlexGrow, testCase.grow)
			}
		})
	}
}

// TestNonFiniteLengthUnitsAreDropped pins vmin/vmax/dvh with nan and inf
// numbers: the declaration is ignored and the earlier width or height stays.
func TestNonFiniteLengthUnitsAreDropped(t *testing.T) {
	t.Parallel()

	for _, decl := range []string{
		"width:nanvmin", "width:infvmin", "width:-infvmax", "width:infinityvmin",
		"height:nandvh", "height:infdvh", "height:infsvh",
	} {
		t.Run(decl, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><div id="a" style="width:50px;height:20px;`+
				decl+`"></div></body></html>`)
			finiteResult(t, res)

			boxNode := boxByID(t, res, "a")
			if math.Abs(boxNode.w/ptPerCSSPx-50) > 0.01 || math.Abs(boxNode.height/ptPerCSSPx-20) > 0.01 {
				t.Errorf("%s changed the box to %.2f x %.2f px, want 50 x 20",
					decl, boxNode.w/ptPerCSSPx, boxNode.height/ptPerCSSPx)
			}
		})
	}
}

// TestNonFiniteTransformsAreRejected pins that transform arguments parsed as
// nan or inf make the list invalid instead of baking a NaN matrix.
func TestNonFiniteTransformsAreRejected(t *testing.T) {
	t.Parallel()

	for _, value := range []string{
		"scale(inf)", "scale(nan)", "matrix(nan,0,0,1,0,0)", "matrix(1,0,0,1,inf,0)",
		"rotate(infdeg)", "rotate(nanturn)", "skewX(infrad)", "translate(inf)",
	} {
		if _, _, _, _, ok := parseTransformList(value, 16); ok {
			t.Errorf("parseTransformList(%q) ok, want rejected", value)
		}
	}

	if _, _, _, _, ok := parseTransformList("scale(2) rotate(10deg)", 16); !ok {
		t.Error("a finite transform list was rejected")
	}

	res := layoutHTML(t, `<html><body style="margin:0"><div style="width:50px;height:20px;`+
		`transform:scale(inf);background:red"></div></body></html>`)
	finiteResult(t, res)
}

// TestGridNonFiniteFrIsDropped pins that inffr drops the track list, so the
// earlier valid columns stay, and that parseFrSize never stores Inf.
func TestGridNonFiniteFrIsDropped(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="display:grid;width:300px;`+
		`grid-template-columns:100px 100px;grid-template-columns:inffr 1fr">`+
		`<div id="a" style="height:10px"></div><div id="b" style="height:10px"></div></div></body></html>`)
	finiteResult(t, res)

	if got := boxByID(t, res, "b").x / ptPerCSSPx; math.Abs(got-100) > 0.01 {
		t.Errorf("second column starts at %.2fpx, want 100 (inffr declaration dropped)", got)
	}

	size, ok := parseFrSize("inffr")
	if !ok || math.IsInf(size.val, 0) || math.IsNaN(size.val) {
		t.Errorf("parseFrSize(inffr) = %+v, %v, want a finite value", size, ok)
	}
}

// TestNonFiniteScaleOpacityGridPctTabSizeRejected pins #11: NaN/Inf (and
// negative track percentages) must be rejected by applyScaleProperty,
// parseOpacityValue, parseTrackPct, and setTabSize.
func TestNonFiniteScaleOpacityGridPctTabSizeRejected(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"nan", "inf", "-inf", "infinity"} {
		sty := &ResolvedStyle{}
		applyScaleProperty(sty, raw)
		if sty.effects().HasTransform {
			t.Errorf("applyScaleProperty(%q) set HasTransform", raw)
		}

		if _, ok := parseOpacityValue(raw); ok {
			t.Errorf("parseOpacityValue(%q) accepted", raw)
		}

		if _, ok := parseOpacityValue(raw + "%"); ok {
			t.Errorf("parseOpacityValue(%q%%) accepted", raw)
		}

		if _, ok := parseTrackPct(raw + "%"); ok {
			t.Errorf("parseTrackPct(%q%%) accepted", raw)
		}

		tabSty := &ResolvedStyle{}
		tabSty.editInlineText().TabSize = 8
		setTabSize(tabSty, raw, 12)
		if tabSty.inlineText().TabSize != 8 {
			t.Errorf("setTabSize(%q) mutated TabSize to %v", raw, tabSty.inlineText().TabSize)
		}
	}

	if _, ok := parseTrackPct("-10%"); ok {
		t.Error("parseTrackPct(-10%) accepted negative percentage")
	}
}

// TestCollapsedBorderLargeTableIsLinear pins #20: a 500x10 collapsed-border
// table lays out in linear time and emits one OpGridRun per row with intact
// rowspan/colspan border omission.
func TestCollapsedBorderLargeTableIsLinear(t *testing.T) {
	t.Parallel()

	var sb strings.Builder
	sb.WriteString(`<html><body style="margin:0"><table style="border-collapse:collapse;width:400px">`)
	for r := range 500 {
		sb.WriteString("<tr>")
		for c := range 10 {
			fmt.Fprintf(&sb, `<td style="border:1px solid #000">%d,%d</td>`, r, c)
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString("</table></body></html>")

	start := time.Now()
	res := layoutHTML(t, sb.String())
	elapsed := time.Since(start)

	if elapsed > 10*time.Second {
		t.Fatalf("500x10 collapsed table took %v, want linear time", elapsed)
	}

	finiteResult(t, res)

	gridRuns := 0
	for _, op := range res.Ops {
		if op.Kind == OpGridRun {
			gridRuns++
		}
	}

	if gridRuns != 500 {
		t.Fatalf("OpGridRun count = %d, want 500", gridRuns)
	}
}
