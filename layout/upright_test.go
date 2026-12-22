package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

func TestExpandUprightText(t *testing.T) {
	t.Parallel()

	const source = `<style>body{margin:0}</style><div style="writing-mode:vertical-rl">汉字ab</div>`

	display, err := layout.DisplayList(t.Context(), styledOf(t, source))
	if err != nil {
		t.Fatal(err)
	}

	expanded := display.ExpandUprightText()

	var texts []string

	for _, op := range expanded.Ops {
		if op.Kind == layout.DisplayOpText {
			texts = append(texts, op.Text)
		}
	}

	if len(texts) != 3 || texts[0] != "汉" || texts[1] != "字" || texts[2] != "ab" {
		t.Fatalf("expanded texts = %q", texts)
	}

	if len(expanded.OpOwners) != len(expanded.Ops) || len(expanded.Order) != len(expanded.Ops) {
		t.Errorf("owners %d, order %d, ops %d", len(expanded.OpOwners), len(expanded.Order), len(expanded.Ops))
	}
}
