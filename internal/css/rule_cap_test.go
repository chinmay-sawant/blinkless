package css

import (
	"errors"
	"strings"
	"testing"
)

// TestParseStopsAtRuleCap pins that the rule cap applies while parsing, at the
// top level and inside a nested block, so the rules past the cap are never built.
func TestParseStopsAtRuleCap(t *testing.T) {
	t.Parallel()

	rules := strings.Repeat("a{}", maxParsedRules+1)

	for name, src := range map[string]string{
		"top level": rules,
		"in @media": "@media all{" + rules + "}",
	} {
		if _, err := Parse(src); !errors.Is(err, errTooManyRules) {
			t.Errorf("%s: Parse error = %v, want errTooManyRules", name, err)
		}
	}

	if _, err := Parse(strings.Repeat("a{}", 1000)); err != nil {
		t.Fatalf("Parse of an ordinary sheet failed: %v", err)
	}
}

func TestParseStopsAtSelectorAndDeclarationCap(t *testing.T) {
	t.Parallel()

	manySelectors := strings.Repeat("a,", maxParsedRules) + "a{}"
	if _, err := Parse(manySelectors); !errors.Is(err, errTooManyRules) {
		t.Errorf("many selectors: Parse error = %v, want errTooManyRules", err)
	}

	manyDecls := "a{" + strings.Repeat("x:1;", maxParsedRules+1) + "}"
	if _, err := Parse(manyDecls); !errors.Is(err, errTooManyRules) {
		t.Errorf("many decls: Parse error = %v, want errTooManyRules", err)
	}
}
