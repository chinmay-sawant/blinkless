package css

import "testing"

func declValue(r Rule, prop string) string {
	for _, d := range r.Decls {
		if d.Prop == prop {
			return d.Value
		}
	}

	return ""
}

func TestEscapedQuoteInStringKeepsLaterRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
	}{
		{"content escaped dquote", `.a::after{content:"\""} .b{color:red}`},
		{"content escaped then color", `.a::after{content:"\""; width:1px} .b{color:red}`},
		{"font family escaped", `.a{font-family:"A \"B\""} .b{color:red}`},
		{"single quote escaped", `.a::after{content:'\''} .b{color:red}`},
		{"comment opener in string", `.a::after{content:"/*"} .b{color:red}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sheet := mustSheet(t, tt.src)
			if len(sheet.Rules) != 2 {
				t.Fatalf("got %d rules, want 2: %+v", len(sheet.Rules), sheet.Rules)
			}

			if got := declValue(sheet.Rules[1], "color"); got != "red" {
				t.Errorf(".b color = %q, want red", got)
			}
		})
	}
}

func TestEscapedQuoteKeepsSiblingDeclaration(t *testing.T) {
	t.Parallel()

	sheet := mustSheet(t, `.a{content:"\""; color:red}`)
	if len(sheet.Rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(sheet.Rules))
	}

	if got := declValue(sheet.Rules[0], "color"); got != "red" {
		t.Errorf("color = %q, want red", got)
	}

	if got := declValue(sheet.Rules[0], "content"); got != `"\""` {
		t.Errorf("content = %q", got)
	}
}

func TestStripCommentsIgnoresQuotedOpener(t *testing.T) {
	t.Parallel()

	const src = `a{content:"/*"} /* real */ b{color:red} c{content:"*/"}`

	want := `a{content:"/*"}  b{color:red} c{content:"*/"}`
	if got := stripComments(src); got != want {
		t.Errorf("stripComments = %q, want %q", got, want)
	}

	// A stray apostrophe must not hide a later comment.
	if got := stripComments("a{b:it's} /* x */ c{}"); got != "a{b:it's}  c{}" {
		t.Errorf("stray quote: %q", got)
	}
}
