package layout

import "testing"

func TestUADefaultQuotes(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><p>She said <q>hello <q>inner</q></q>.</p></body></html>`)
	if got := joinedPaintText(res); got != "She said “hello ‘inner’”." {
		t.Fatalf("default q: %q", got)
	}

	res = layoutHTML(t, `<html lang="de"><body style="margin:0"><q>Hallo</q></body></html>`)
	if got := joinedPaintText(res); got != "„Hallo“" {
		t.Fatalf("de q: %q", got)
	}

	res = layoutHTML(t, `<html><body style="margin:0"><q style="quotes:'«' '»'">x</q></body></html>`)
	if got := joinedPaintText(res); got != "«x»" {
		t.Fatalf("custom quotes: %q", got)
	}

	res = layoutHTML(t, `<html><body style="margin:0"><q>x</q></body></html>`, sheet(t, `q::before{content:none} q::after{content:none}`))
	if got := joinedPaintText(res); got != "x" {
		t.Fatalf("author override: %q", got)
	}
}
