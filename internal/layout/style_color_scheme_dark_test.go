package layout

import (
	"slices"
	"strings"
	"testing"
)

// TestColorSchemeUsesDarkMatchesFields holds the in-place token walk to the
// strings.Fields definition it replaced, and requires zero allocations.
func TestColorSchemeUsesDarkMatchesFields(t *testing.T) {
	t.Parallel()

	cases := []string{
		"", "normal", "light", "dark", "DARK", "Light Dark", "light dark",
		"dark light", "only dark", "only light", "  dark  ", "\tlight\ndark",
		"darker", "notdark", "light  ", "dark\flight",
	}

	for _, scheme := range cases {
		tokens := strings.Fields(strings.ToLower(scheme))
		want := slices.Contains(tokens, colorSchemeDark) && !slices.Contains(tokens, colorSchemeLight)

		if got := colorSchemeUsesDark(scheme); got != want {
			t.Errorf("colorSchemeUsesDark(%q) = %v, want %v", scheme, got, want)
		}
	}
}

func TestColorSchemeUsesDarkDoesNotAllocate(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = colorSchemeUsesDark("Light Dark")
		_ = colorSchemeUsesDark("normal")
	})
	if allocs != 0 {
		t.Fatalf("colorSchemeUsesDark allocates %v times per run", allocs)
	}
}
