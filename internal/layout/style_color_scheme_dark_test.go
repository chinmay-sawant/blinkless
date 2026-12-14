package layout

import (
	"strings"
	"testing"
)

// TestColorSchemeHasDarkMatchesFields holds the in-place token walk to the
// strings.Fields definition it replaced, and requires zero allocations.
func TestColorSchemeHasDarkMatchesFields(t *testing.T) {
	t.Parallel()

	cases := []string{
		"", "normal", "light", "dark", "DARK", "Light Dark", "light dark",
		"dark light", "only dark", "only light", "  dark  ", "\tlight\ndark",
		"darker", "notdark", "light  ", "dark\flight",
	}

	for _, scheme := range cases {
		want := false

		for _, token := range strings.Fields(strings.ToLower(scheme)) {
			if token == colorSchemeDark {
				want = true
			}
		}

		if got := colorSchemeHasDark(scheme); got != want {
			t.Errorf("colorSchemeHasDark(%q) = %v, want %v", scheme, got, want)
		}
	}
}

func TestColorSchemeHasDarkDoesNotAllocate(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = colorSchemeHasDark("Light Dark")
		_ = colorSchemeHasDark("normal")
	})
	if allocs != 0 {
		t.Fatalf("colorSchemeHasDark allocates %v times per run", allocs)
	}
}
