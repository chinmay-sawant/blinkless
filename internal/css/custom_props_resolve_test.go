package css

import (
	"fmt"
	"strings"
	"testing"
)

func TestResolveCustomPropsEmbeddedVar(t *testing.T) {
	t.Parallel()

	got := ResolveCustomProps(map[string]string{
		"--accent": "red",
		"--u":      "4px",
		"--border": "1px solid var(--accent)",
		"--w":      "calc(var(--u) * 2)",
		"--c1":     "var(--c2)",
		"--c2":     "var(--c1)",
	}, nil)

	if got["--border"] != "1px solid red" {
		t.Errorf("--border = %q", got["--border"])
	}

	if got["--w"] != "calc(4px * 2)" {
		t.Errorf("--w = %q", got["--w"])
	}

	if got["--c1"] != "" {
		t.Errorf("cycle = %q, want empty", got["--c1"])
	}
}

func TestResolveCustomPropsLongChainCapped(t *testing.T) {
	t.Parallel()

	const n = 1000

	declared := map[string]string{fmt.Sprintf("--v%d", n): "end"}
	for i := range n {
		declared[fmt.Sprintf("--v%d", i)] = fmt.Sprintf("var(--v%d)", i+1)
	}

	for range 5 {
		got := ResolveCustomProps(declared, nil)

		if got["--v0"] != "" {
			t.Fatalf("--v0 = %q, want invalid beyond the depth cap", got["--v0"])
		}

		// Short chains still resolve, independent of iteration order.
		if got[fmt.Sprintf("--v%d", n-3)] != "end" {
			t.Fatalf("short tail = %q, want end", got[fmt.Sprintf("--v%d", n-3)])
		}
	}
}

func TestCustomPropertyNamesCaseSensitive(t *testing.T) {
	t.Parallel()

	decls := ParseInline("--colorPrimary: red; --colorprimary: blue; COLOR: green")
	if len(decls) != 3 || decls[0].Prop != "--colorPrimary" || decls[1].Prop != "--colorprimary" || decls[2].Prop != "color" {
		t.Fatalf("decls = %#v", decls)
	}

	got := ResolveCustomProps(map[string]string{
		"--colorPrimary": "red",
		"--colorprimary": "blue",
		"--a":            "var(--colorPrimary)",
		"--b":            "var(--colorprimary)",
	}, nil)

	if got["--a"] != "red" || got["--b"] != "blue" {
		t.Fatalf("a=%q b=%q", got["--a"], got["--b"])
	}
}

func TestSupportsPreservesCustomPropertyCase(t *testing.T) {
	t.Parallel()

	sheet, err := Parse(`@supports (--myColor: red) { p { color: green } }`)
	if err != nil {
		t.Fatal(err)
	}

	if len(sheet.Rules) != 1 || sheet.Rules[0].Supports == nil {
		t.Fatalf("rules = %#v", sheet.Rules)
	}

	if sheet.Rules[0].Supports.Prop != "--myColor" {
		t.Fatalf("Supports.Prop = %q, want %q", sheet.Rules[0].Supports.Prop, "--myColor")
	}

	if !SupportsMatches(sheet.Rules[0].Supports, func(prop, value string) bool {
		return prop == "--myColor" && value == "red"
	}) {
		t.Fatal("SupportsMatches did not pass --myColor verbatim")
	}
}

func TestResolveCustomPropsDoublingChainBounded(t *testing.T) {
	t.Parallel()

	declared := map[string]string{"--a0": "x"}
	for i := 1; i <= 40; i++ {
		declared[fmt.Sprintf("--a%d", i)] = fmt.Sprintf("var(--a%d) var(--a%d)", i-1, i-1)
	}

	declared["--ok"] = "1px solid var(--a0)"

	got := ResolveCustomProps(declared, nil)

	for name, v := range got {
		if len(v) > maxResolvedValueLen {
			t.Fatalf("%s expanded to %d bytes, cap is %d", name, len(v), maxResolvedValueLen)
		}
	}

	if got["--a40"] != "" && len(got["--a40"]) > 1 {
		t.Errorf("--a40 = %d bytes, want invalid", len(got["--a40"]))
	}

	if got["--a3"] != "x x x x x x x x" {
		t.Errorf("--a3 = %q", got["--a3"])
	}

	if got["--ok"] != "1px solid x" {
		t.Errorf("--ok = %q", got["--ok"])
	}
}

func TestResolveVarsCapsLength(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("a", maxResolvedValueLen/2+1)
	got := ResolveVars("var(--b) var(--b)", func(string) (string, bool) { return big, true })

	if got != "" {
		t.Errorf("over-long ResolveVars = %d bytes, want empty", len(got))
	}
}

func TestResolveVarFallbackMultipleVars(t *testing.T) {
	t.Parallel()

	vars := map[string]string{
		"--a": "1px",
		"--b": "solid",
		"--c": "red",
	}
	lookup := func(name string) (string, bool) {
		v, ok := vars[name]

		return v, ok
	}

	if got := ResolveVar("var(--missing, var(--a) var(--b) var(--c))", lookup); got != "1px solid red" {
		t.Errorf("ResolveVar multi-var fallback = %q, want %q", got, "1px solid red")
	}

	if got := ResolveVar("var(--a) var(--b)", lookup); got != "1px solid" {
		t.Errorf("ResolveVar adjacent vars = %q, want %q", got, "1px solid")
	}

	// Malformed empty var() must terminate without recursing infinitely.
	if got := ResolveVar("var()", lookup); got != "var()" {
		t.Errorf("ResolveVar empty var() = %q, want %q", got, "var()")
	}
}
