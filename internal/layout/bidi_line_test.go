package layout

import (
	"cmp"
	"slices"
	"strings"
	"testing"
)

func TestReorderBidiUnitsKeepsNumberInsideRTL(t *testing.T) {
	t.Parallel()

	// Logical: "ab", "אב", "12", "גד" in a left-to-right line.
	units := []bidiUnit{
		{item: inlineItem{text: "ab"}, level: 0},
		{item: inlineItem{text: "אב"}, level: 1},
		{item: inlineItem{text: "12"}, level: 2},
		{item: inlineItem{text: "גד"}, level: 1},
	}
	reorderBidiUnits(units)

	got := make([]string, len(units))
	for i := range units {
		got[i] = units[i].item.text
	}

	if want := []string{"ab", "גד", "12", "אב"}; !slices.Equal(got, want) {
		t.Fatalf("visual order %q, want %q", got, want)
	}
}

func TestResolveBidiLevels(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		texts []string
		rtl   bool
		want  []int
	}{
		{"hebrew inside latin", []string{"hello", " ", "שלום", " ", "עולם", " ", "world"}, false, []int{0, 0, 1, 1, 1, 0, 0}},
		{"latin inside hebrew", []string{"שלום", " ", "ABC", " ", "עולם"}, true, []int{1, 1, 2, 1, 1}},
		{"hebrew first in ltr line", []string{"שלום", " ", "world"}, false, []int{1, 0, 0}},
	} {
		units := make([]bidiUnit, len(testCase.texts))
		for i, text := range testCase.texts {
			units[i].item.text = text
		}

		mark := bidiMarkLTR
		if testCase.rtl {
			mark = bidiMarkRTL
		}

		if !resolveBidiLevels(units, mark, testCase.rtl) {
			t.Fatalf("%s: not analyzed", testCase.name)
		}

		got := make([]int, len(units))
		for i := range units {
			got[i] = units[i].level
		}

		if !slices.Equal(got, testCase.want) {
			t.Errorf("%s: levels %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// lineWords returns each line's words from left to right.
func lineWords(res *Result) []string {
	ops := slices.Clone(res.Ops)
	ops = slices.DeleteFunc(ops, func(op Op) bool { return op.Kind != OpText || strings.TrimSpace(op.Text) == "" })
	slices.SortStableFunc(ops, func(a, b Op) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })

	var lines []string

	for i, op := range ops {
		word := strings.TrimSpace(op.Text)
		if i > 0 && op.Y == ops[i-1].Y {
			lines[len(lines)-1] += " " + word

			continue
		}

		lines = append(lines, word)
	}

	return lines
}

func TestMultiLineRTLBreaksInLogicalOrder(t *testing.T) {
	t.Parallel()

	for _, attr := range []string{`style="direction:rtl;width:90px"`, `dir="rtl" style="width:90px"`} {
		res := layoutHTML(t, `<body style="margin:0;font:14px 'DejaVu Sans'">`+
			`<div `+attr+`>אא בב גג דד הה וו</div>`)

		got := lineWords(res)
		if len(got) < 2 || !strings.HasSuffix(got[0], "בב אא") {
			t.Errorf("%s: lines %q, want the first words on line 1, right to left", attr, got)
		}
	}
}

func TestHebrewInsideLatinKeepsLatinOrder(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><p>hello <b>אא</b> <i>בב</i> world</p>`)

	if got, want := lineWords(res), []string{"hello בב אא world"}; !slices.Equal(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
}
