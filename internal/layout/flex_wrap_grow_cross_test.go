package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// A wrapped item that grows past its own width must size its line from the
// grown width, or the next line overlaps content that scales with width.
func TestFlexWrapGrownItemLineHeight(t *testing.T) {
	t.Parallel()

	const doc = `<html><body><div class="row"><div class="card"><div class="art"></div></div><div class="card"><div class="art"></div></div><div class="card"><div class="art"></div></div><div class="card"><div class="art"></div></div></div></body></html>`

	const cssSrc = `body{margin:0}
.row{display:flex;flex-wrap:wrap;width:500pt}
.card{flex:1 1 200pt;width:200pt}
.art{aspect-ratio:2/1;background:#000}`

	res, err := Layout(mustParse(t, doc), Options{
		Width: 600, Height: 400, Sheets: []*css.Stylesheet{sheet(t, cssSrc)}, Background: true,
	})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	var ys []float64
	for _, op := range res.Ops {
		if op.H > 100 {
			ys = append(ys, op.Y)
		}
	}
	if len(ys) != 4 || ys[2]-ys[0] < 124 {
		t.Fatalf("art tops = %v, want two rows, 125pt apart", ys)
	}
}
