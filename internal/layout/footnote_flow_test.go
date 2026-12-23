package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func TestFootnoteLeavesCallAndMarkedBody(t *testing.T) {
	t.Parallel()

	root, err := html.Parse(`<p>Alpha<span class="f">Note</span> beta</p>`)
	if err != nil {
		t.Fatal(err)
	}

	sheet, err := css.Parse(".f{float:footnote}")
	if err != nil {
		t.Fatal(err)
	}

	res, err := Layout(root, Options{Width: 200, Height: 400, Sheets: []*css.Stylesheet{sheet}})
	if err != nil {
		t.Fatal(err)
	}

	ops := map[string]Op{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			ops[op.Text] = op
		}
	}

	call, body, after := ops["1"], ops["1. Note"], ops[" beta"]
	if number, rise := call.FootnoteCall(); number != 1 || rise <= 0 {
		t.Fatalf("call = %d rise %g, ops %v", number, rise, ops)
	}

	if call.Y >= after.Y || call.Size >= after.Size || body.Y <= after.Y {
		t.Fatalf("want a superscript call in the line and the body below: %v", ops)
	}
}
