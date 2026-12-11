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
