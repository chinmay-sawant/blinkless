package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestReplacedBlockMargins checks where a block-level picture of 100pt lands
// in a container of 500pt, and that what it paints moves with its box.
func TestReplacedBlockMargins(t *testing.T) {
	t.Parallel()

	const (
		img = `<img src="p.png">`
		svg = `<svg viewBox="0 0 100 40" preserveAspectRatio="none"><rect width="100" height="40"/></svg>`
	)

	tests := []struct {
		name, decls string
		wantX       float64
	}{
		{"zero auto", `margin: 0 auto`, 200},
		{"left auto", `margin-left: auto`, 400},
		{"left auto and a right margin", `margin: 0 30pt 0 auto`, 370},
		{"right auto", `margin: 0 auto 0 30pt`, 30},
		{"lengths", `margin: 0 20pt 0 30pt`, 30},
		{"no margin", ``, 0},
		{"with a frame", `margin: 0 auto; padding: 5pt; border: 5pt solid red`, 190},
		{"relative", `margin: 0 auto; position: relative; left: 7pt`, 207},
		{"wider than the container", `margin: 0 auto; width: 600pt`, 0},
		{"floated", `margin: 0 auto; float: left`, 0},
		{"inline", `margin: 0 auto; display: inline`, 0},
	}

	for _, tc := range tests {
		for tag, markup := range map[string]string{cssTagImg: img, cssTagSVG: svg} {
			t.Run(tag+" "+tc.name, func(t *testing.T) {
				t.Parallel()

				res, err := Layout(mustParse(t, `<html><body>`+markup+`</body></html>`), Options{
					Width: testViewport, Height: 800, Background: true,
					Images: func(string) ([]byte, error) { return tinyPNG(10, 4), nil },
					Sheets: []*css.Stylesheet{sheet(t, `html, body { margin: 0; } `+
						tag+` { display: block; width: 100pt; height: 40pt; `+tc.decls+` }`)},
				})
				if err != nil {
					t.Fatal(err)
				}

				images := opsOfKind(res, OpImage)
				if len(images) != 1 {
					t.Fatalf("%d images painted, want 1", len(images))
				}

				inset := 0.0
				if tc.name == "with a frame" {
					inset = 10
				}

				if !near(images[0].X, tc.wantX+inset) {
					t.Errorf("painted at x %.2f, want %.2f", images[0].X, tc.wantX+inset)
				}

				if tc.name == "inline" {
					return
				}

				if box := findBox(t, res, tag); !near(box.x, tc.wantX) {
					t.Errorf("box at x %.2f, want %.2f", box.x, tc.wantX)
				}
			})
		}
	}
}

func TestReplacedBlockInRTLContainer(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg></body></html>`,
		sheet(t, `html, body { margin: 0; } body { direction: rtl; } svg { display: block; width: 100pt; height: 40pt; }`))
	if box := findBox(t, res, "svg"); !near(box.x, 400) {
		t.Errorf("box at x %.2f, want 400", box.x)
	}
}
