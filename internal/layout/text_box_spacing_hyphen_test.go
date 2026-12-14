package layout

import (
	"strings"
	"testing"
)

func TestTextBoxTrimBothShrinksHalfLeading(t *testing.T) {
	t.Parallel()

	plain := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;font-size:20pt;line-height:2">Hg</p></body></html>`)
	trimmed := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;font-size:20pt;line-height:2;`+
		`text-box:trim-both cap alphabetic">Hg</p></body></html>`)

	if trimmed.Height >= plain.Height-0.5 {
		t.Fatalf("trim-both height %v not smaller than untrimmed %v", trimmed.Height, plain.Height)
	}

	sty := initialStyle()
	applyTextBoxProps(&sty, "text-box", "trim-both cap alphabetic", 12, nil, nil, false)

	if sty.inlineText().TextBoxTrim != "trim-both" || sty.inlineText().TextBoxEdgeOver != "cap" || sty.inlineText().TextBoxEdgeUnder != "alphabetic" {
		t.Fatalf("shorthand apply: trim=%q over=%q under=%q", sty.inlineText().TextBoxTrim, sty.inlineText().TextBoxEdgeOver, sty.inlineText().TextBoxEdgeUnder)
	}
}

func TestTextAutospaceIdeographAlpha(t *testing.T) {
	t.Parallel()

	plain := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;font-size:16pt;text-autospace:no-autospace">漢A</p>`+
		`</body></html>`)
	spaced := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;font-size:16pt;text-autospace:ideograph-alpha">漢A</p>`+
		`</body></html>`)

	wp := firstTextWidth(t, plain, "漢A")
	ws := firstTextWidth(t, spaced, "漢A")

	if ws <= wp+0.1 {
		t.Fatalf("ideograph-alpha width %v should exceed no-autospace width %v", ws, wp)
	}

	sty := initialStyle()
	applyTextAutospaceProps(&sty, "text-autospace", "ideograph-alpha", 12, nil, nil, false)
	applyTextAutospaceProps(&sty, "text-spacing-trim", "trim-start", 12, nil, nil, false)
	applyTextAutospaceProps(&sty, "text-spacing", "trim-start", 12, nil, nil, false)

	if sty.inlineText().TextAutospace != "ideograph-alpha" || sty.inlineText().TextSpacingTrim != "trim-start" {
		t.Fatalf("autospace/spacing apply: autospace=%q trim=%q spacing=%q",
			sty.inlineText().TextAutospace, sty.inlineText().TextSpacingTrim, sty.inlineText().TextSpacing)
	}
}

func TestTextGroupAlignCenter(t *testing.T) {
	t.Parallel()

	start := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:200pt;font-size:12pt;text-group-align:none">Hi</p>`+
		`</body></html>`)
	center := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:200pt;font-size:12pt;text-group-align:center">Hi</p>`+
		`</body></html>`)

	xs := firstTextX(t, start, "Hi")
	xc := firstTextX(t, center, "Hi")

	if xc <= xs+1 {
		t.Fatalf("text-group-align:center X %v should be right of start X %v", xc, xs)
	}
}

func TestTextSpacingTrimApply(t *testing.T) {
	t.Parallel()

	sty := initialStyle()
	if !applyTextAutospaceProps(&sty, "text-fit", "scale", 12, nil, nil, false) {
		t.Fatal("text-fit apply should consume the declaration")
	}

	if sty.inlineText().TextFit != "scale" {
		t.Fatalf("TextFit=%q, want scale (stored; scale-search consumer not shipped)", sty.inlineText().TextFit)
	}
}

func TestSoftHyphenUsesHyphenateCharacter(t *testing.T) {
	t.Parallel()

	// Narrow box forces a break at the soft hyphen; hyphenate-character "~"
	shy := "super\u00ADcalifragilistic"
	res := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:48pt;font-size:14pt;hyphens:manual;hyphenate-character:'~'">`+
		shy+`</p></body></html>`)

	var sawTilde bool

	for _, textOp := range res.Ops {
		if textOp.Kind == OpText && strings.Contains(textOp.Text, "~") {
			sawTilde = true

			break
		}
	}

	if !sawTilde {
		var texts []string

		for _, textOp := range res.Ops {
			if textOp.Kind == OpText {
				texts = append(texts, textOp.Text)
			}
		}

		t.Fatalf("expected hyphenate-character '~' in a text op, got %q", texts)
	}
}

func TestHyphenateLimitChars(t *testing.T) {
	t.Parallel()

	// SHY after 1 letter: before=1 fails min-before=3.
	blocked := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:40pt;font-size:14pt;hyphens:manual;`+
		`hyphenate-limit-chars:6 3 3;hyphenate-character:'~'">`+
		"a\u00ADbcdefghij</p></body></html>")

	allowed := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:40pt;font-size:14pt;hyphens:manual;`+
		`hyphenate-limit-chars:6 3 3;hyphenate-character:'~'">`+
		"abc\u00ADdefghij</p></body></html>")

	if textOpsContain(blocked, "~") {
		t.Fatal("hyphenate-limit-chars should refuse SHY with only 1 letter before")
	}

	if !textOpsContain(allowed, "~") {
		t.Fatal("hyphenate-limit-chars should allow SHY with 3 letters before and after")
	}

	sty := initialStyle()
	applyHyphenationProps(&sty, "hyphenate-limit-chars", "6 3 3", 12, nil, nil, false)
	applyHyphenationProps(&sty, "hyphenate-limit-zone", "8%", 12, &styleContext{viewportW: 100}, nil, false)
	applyHyphenationProps(&sty, "hyphenate-limit-lines", "2", 12, nil, nil, false)
	applyHyphenationProps(&sty, "hyphenate-limit-last", "always", 12, nil, nil, false)
	applyHyphenationProps(&sty, "hanging-punctuation", "first", 12, nil, nil, false)

	if sty.inlineText().HyphenateLimitMinWord != 6 || sty.inlineText().HyphenateLimitMinBefore != 3 || sty.inlineText().HyphenateLimitMinAfter != 3 {
		t.Fatalf(
			"limit-chars got %d %d %d",
			sty.inlineText().HyphenateLimitMinWord,
			sty.inlineText().HyphenateLimitMinBefore,
			sty.inlineText().HyphenateLimitMinAfter,
		)
	}

	if sty.inlineText().HyphenateLimitZonePct != 8 || sty.inlineText().HyphenateLimitLines != 2 ||
		sty.inlineText().HyphenateLimitLast != "always" || sty.inlineText().HangingPunctuation != "first" {
		t.Fatalf("limit/hanging apply failed: zonePct=%v lines=%d last=%q hang=%q",
			sty.inlineText().HyphenateLimitZonePct, sty.inlineText().HyphenateLimitLines, sty.inlineText().HyphenateLimitLast, sty.inlineText().HangingPunctuation)
	}
}

func TestHangingPunctuationFirst(t *testing.T) {
	t.Parallel()

	plain := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:120pt;font-size:14pt;hanging-punctuation:none">"Hello</p>`+
		`</body></html>`)
	hang := layoutHTML(t, `<html><body style="margin:0">`+
		`<p style="margin:0;width:120pt;font-size:14pt;hanging-punctuation:first">"Hello</p>`+
		`</body></html>`)

	xp := firstTextX(t, plain, `"Hello`)
	xh := firstTextX(t, hang, `"Hello`)

	if xh >= xp-0.1 {
		t.Fatalf("hanging-punctuation:first X %v should be left of plain X %v", xh, xp)
	}
}

func firstTextWidth(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range res.Ops {
		if op.Kind == OpText && op.Text == text {
			return op.W
		}
	}

	t.Fatalf("no text op %q", text)

	return 0
}

func firstTextX(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range res.Ops {
		if op.Kind == OpText && op.Text == text {
			return op.X
		}
	}

	t.Fatalf("no text op %q", text)

	return 0
}

func textOpsContain(res *Result, needle string) bool {
	for _, op := range res.Ops {
		if op.Kind == OpText && strings.Contains(op.Text, needle) {
			return true
		}
	}

	return false
}

func TestHyphenateLimitLastBlocksPenultimateBreak(t *testing.T) {
	t.Parallel()

	doc := func(limit, hyphens, text string) *Result {
		return layoutHTML(t, `<html><body style="margin:0">`+
			`<div style="width:86px;padding:4px 6px;border:1px solid #94a3b8;box-sizing:border-box;`+
			`font-size:8.5pt;line-height:1.25;hyphens:`+hyphens+`;hyphenate-limit-last:`+limit+`;">`+
			text+`</div></body></html>`)
	}

	allow := doc("none", "manual", "A deter\u00ADmination")
	block := doc("always", "manual", "A deter\u00ADmination")

	if !textOpsContain(allow, "-") {
		t.Fatalf("hyphenate-limit-last:none should break at soft hyphen, got %v", opsOfKind(allow, OpText))
	}

	if textOpsContain(block, "-") {
		t.Fatalf("hyphenate-limit-last:always should suppress hyphenation before last line, got %v", opsOfKind(block, OpText))
	}

	if !textOpsContain(block, "determination") {
		t.Fatalf("hyphenate-limit-last:always should keep whole word on last line, got %v", opsOfKind(block, OpText))
	}

	autoAllow := doc("none", "auto", "A determination")
	autoBlock := doc("always", "auto", "A determination")

	if !textOpsContain(autoAllow, "-") {
		t.Fatalf("hyphens:auto with hyphenate-limit-last:none should hyphenate, got %v", opsOfKind(autoAllow, OpText))
	}

	if textOpsContain(autoBlock, "-") {
		t.Fatalf("hyphens:auto with hyphenate-limit-last:always should suppress penultimate hyphenation, got %v", opsOfKind(autoBlock, OpText))
	}
}

func TestHyphenateLimitZoneRejectsLargeSlack(t *testing.T) {
	t.Parallel()

	doc := func(zone string) *Result {
		return layoutHTML(t, `<html><body style="margin:0">`+
			`<div style="width:94px;padding:4px 6px;border:1px solid #94a3b8;box-sizing:border-box;`+
			`font-size:8.5pt;line-height:1.25;hyphens:manual;hyphenate-limit-zone:`+zone+`;">`+
			"An extra\u00ADordinary word.</div></body></html>")
	}

	zeroZone := doc("0%")
	fivePct := doc("5%")

	if !textOpsContain(zeroZone, "extra-") {
		t.Fatalf("hyphenate-limit-zone:0%% should allow soft hyphen break, got %v", opsOfKind(zeroZone, OpText))
	}

	if textOpsContain(fivePct, "extra-") {
		t.Fatalf("hyphenate-limit-zone:5%% should reject soft hyphen break leaving large slack, got %v", opsOfKind(fivePct, OpText))
	}
}
