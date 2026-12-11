package style

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestRuleIndexNumbersOrderAndLayersAcrossSheets pins that a rule's order
// continues across sheets and that one layer name keeps one rank.
func TestRuleIndexNumbersOrderAndLayersAcrossSheets(t *testing.T) {
	t.Parallel()

	first, err := css.Parse(`@layer a, b; p{height:1px} p{height:2px}`)
	if err != nil {
		t.Fatalf("Parse first: %v", err)
	}

	second, err := css.Parse(`@layer b{p{height:3px}} @layer a{p{height:4px}} @layer{p{height:5px}} p{height:6px}`)
	if err != nil {
		t.Fatalf("Parse second: %v", err)
	}

	index := NewRuleIndex([]*css.Stylesheet{first, second})

	// first has orders 0 and 1, so the second sheet continues at 2.
	cands := make([]RuleSel, len(second.Rules))
	for i := range second.Rules {
		cands[i] = RuleSel{Sheet: 1, Rule: &second.Rules[i]}
	}

	wantOrder := []int{2, 3, 4, 5}
	// a is ranked before b in the first sheet, so b outranks a. The anonymous
	// layer is new, and the unlayered rule stays at 0.
	wantLayer := []int{2, 1, 3, 0}

	for i, cand := range cands {
		if got := index.Order(cand); got != wantOrder[i] {
			t.Errorf("rule %d: Order = %d, want %d", i, got, wantOrder[i])
		}

		if got := index.Layer(cand); got != wantLayer[i] {
			t.Errorf("rule %d: Layer = %d, want %d", i, got, wantLayer[i])
		}
	}

	if got := (*RuleIndex)(nil).Layer(cands[0]); got != cands[0].Rule.Layer {
		t.Errorf("nil index Layer = %d, want the rule's own %d", got, cands[0].Rule.Layer)
	}
}

func TestCrossSheetRanksSublayerBelowParent(t *testing.T) {
	t.Parallel()

	first, err := css.Parse(`@layer outer { p { color: red } } @layer later { p { color: green } }`)
	if err != nil {
		t.Fatalf("Parse first: %v", err)
	}

	second, err := css.Parse(`@layer outer.inner { p { color: blue } }`)
	if err != nil {
		t.Fatalf("Parse second: %v", err)
	}

	index := NewRuleIndex([]*css.Stylesheet{first, second})

	outerRank := index.Layer(RuleSel{Sheet: 0, Rule: &first.Rules[0]})
	laterRank := index.Layer(RuleSel{Sheet: 0, Rule: &first.Rules[1]})
	innerRank := index.Layer(RuleSel{Sheet: 1, Rule: &second.Rules[0]})

	if !(innerRank < outerRank && outerRank < laterRank) {
		t.Fatalf("ranks: inner=%d outer=%d later=%d, want inner < outer < later",
			innerRank, outerRank, laterRank)
	}
}

func TestCrossSheetRanksAnonymousWrappedImportDoesNotCollide(t *testing.T) {
	t.Parallel()

	imported, err := css.Parse(`@layer theme { p { color: red } }`)
	if err != nil {
		t.Fatal(err)
	}
	imported.WrapInLayer("")

	mainSheet, err := css.Parse(`@layer theme { p { color: blue } }`)
	if err != nil {
		t.Fatal(err)
	}

	index := NewRuleIndex([]*css.Stylesheet{imported, mainSheet})
	importedRank := index.Layer(RuleSel{Sheet: 0, Rule: &imported.Rules[0]})
	mainRank := index.Layer(RuleSel{Sheet: 1, Rule: &mainSheet.Rules[0]})

	if importedRank == mainRank {
		t.Fatalf("anonymous-wrapped inner @layer theme collided with top-level @layer theme (both rank %d)", importedRank)
	}
}
