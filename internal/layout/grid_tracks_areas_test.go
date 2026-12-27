package layout

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func TestGridTracksMinmaxCalcVarAndFixedFr(t *testing.T) {
	t.Parallel()

	t.Run("fixed-and-fr-220px-1fr", func(t *testing.T) {
		t.Parallel()

		doc := `<style>
			* { box-sizing: border-box; }
			body { margin: 0; }
			.g { display: grid; grid-template-columns: 220px 1fr; width: 960px; }
			.a { background: #f1f5f9; height: 40px; }
			.b { background: #e2e8f0; height: 40px; }
		</style>
		<div class="g"><div class="a"></div><div class="b"></div></div>`

		rects := gridTestColorRects(t, doc, 720, 480)
		a := rects["#f1f5f9"]
		b := rects["#e2e8f0"]

		// 220px = 165pt, 740px = 555pt
		if math.Abs(a.W-165) > 1.5 {
			t.Fatalf("col A width=%.2fpt, want 165pt (220px)", a.W)
		}

		if math.Abs(b.X-165) > 1.5 || math.Abs(b.W-555) > 1.5 {
			t.Fatalf("col B rect=(x=%.2f, w=%.2f), want (165, 555)", b.X, b.W)
		}
	})

	t.Run("three-col-220px-minmax-0-1fr-220px", func(t *testing.T) {
		t.Parallel()

		doc := `<style>
			* { box-sizing: border-box; }
			body { margin: 0; }
			.g { display: grid; grid-template-columns: 220px minmax(0, 1fr) 220px; width: 960px; column-gap: 20px; }
			.l { background: #fee2e2; height: 40px; }
			.m { background: #dcfce7; height: 40px; }
			.r { background: #dbeafe; height: 40px; }
		</style>
		<div class="g"><div class="l"></div><div class="m"></div><div class="r"></div></div>`

		rects := gridTestColorRects(t, doc, 720, 480)
		l := rects["#fee2e2"]
		m := rects["#dcfce7"]
		r := rects["#dbeafe"]

		// 960px - 220px - 220px - 2*20px = 480px = 360pt
		if math.Abs(l.W-165) > 1.5 {
			t.Fatalf("left width=%.2fpt, want 165pt", l.W)
		}

		if math.Abs(m.X-180) > 1.5 || math.Abs(m.W-360) > 1.5 {
			t.Fatalf("main rect=(x=%.2f, w=%.2f), want (180, 360)", m.X, m.W)
		}

		if math.Abs(r.X-555) > 1.5 || math.Abs(r.W-165) > 1.5 {
			t.Fatalf("right rect=(x=%.2f, w=%.2f), want (555, 165)", r.X, r.W)
		}
	})

	t.Run("minmax-0-fixed-maximizes-before-fr-and-min-content", func(t *testing.T) {
		t.Parallel()

		doc := `<style>
			* { box-sizing: border-box; }
			body { margin: 0; }
			.g1 { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 400px) minmax(0, 1fr); width: 800px; }
			.g1 .a { background: #ff0000; height: 20px; }
			.g1 .b { background: #00ff00; height: 20px; }
			.g1 .c { background: #0000ff; height: 20px; }
			.g2 { display: grid; grid-template-columns: minmax(0, 600px) min-content; width: 800px; }
			.g2 .m { background: #ffff00; height: 20px; }
			.g2 .s { background: #00ffff; width: 120px; height: 20px; }
		</style>
		<div class="g1"><div class="a"></div><div class="b"></div><div class="c"></div></div>
		<div class="g2"><div class="m"></div><div class="s"></div></div>`

		rects := gridTestColorRects(t, doc, 600, 400)

		// g1: 800px total -> middle minmax(0, 400px) maximizes to 400px (300pt),
		// outer 1fr tracks split remaining 400px -> 200px (150pt) each.
		if math.Abs(rects["#ff0000"].W-150) > 1.5 {
			t.Fatalf("g1 left=%.2fpt, want 150pt", rects["#ff0000"].W)
		}

		if math.Abs(rects["#00ff00"].W-300) > 1.5 {
			t.Fatalf("g1 center=%.2fpt, want 300pt", rects["#00ff00"].W)
		}

		if math.Abs(rects["#0000ff"].W-150) > 1.5 {
			t.Fatalf("g1 right=%.2fpt, want 150pt", rects["#0000ff"].W)
		}

		// g2: 800px total, right min-content=120px (90pt), left minmax(0, 600px) grows to 600px (450pt).
		if math.Abs(rects["#ffff00"].W-450) > 1.5 {
			t.Fatalf("g2 main=%.2fpt, want 450pt", rects["#ffff00"].W)
		}

		if math.Abs(rects["#00ffff"].X-450) > 1.5 {
			t.Fatalf("g2 side x=%.2fpt, want 450pt", rects["#00ffff"].X)
		}
	})

	t.Run("calc-and-var-and-line-names", func(t *testing.T) {
		t.Parallel()

		doc := `<style>
			:root { --rail: 200px; --gap: 20px; }
			* { box-sizing: border-box; }
			body { margin: 0; }
			.g {
				display: grid;
				grid-template-columns: [start] var(--rail) [main] calc(100% - var(--rail) - var(--gap)) [end];
				column-gap: var(--gap);
				width: 800px;
			}
			.a { background: #fde68a; height: 30px; }
			.b { background: #a7f3d0; height: 30px; }
		</style>
		<div class="g"><div class="a"></div><div class="b"></div></div>`

		rects := gridTestColorRects(t, doc, 600, 400)
		a := rects["#fde68a"]
		b := rects["#a7f3d0"]

		// 200px = 150pt, gap = 15pt, calc(800 - 200 - 20) = 580px = 435pt
		if math.Abs(a.W-150) > 1.5 {
			t.Fatalf("rail width=%.2fpt, want 150pt", a.W)
		}

		if math.Abs(b.X-165) > 1.5 || math.Abs(b.W-435) > 1.5 {
			t.Fatalf("main rect=(x=%.2f, w=%.2f), want (165, 435)", b.X, b.W)
		}
	})

	t.Run("min-height-stretches-grid-rows-and-items", func(t *testing.T) {
		t.Parallel()

		doc := `<style>
			* { box-sizing: border-box; }
			body { margin: 0; }
			.docs-shell {
				display: grid;
				grid-template-columns: 220px 1fr;
				min-height: 600px;
			}
			.sidebar { background: #f1f5f9; padding: 20px 16px; }
			.content { background: #fef3c7; padding: 24px 32px; }
		</style>
		<div class="docs-shell">
			<aside class="sidebar">Nav</aside>
			<main class="content">Body</main>
		</div>`

		rects := gridTestColorRects(t, doc, 720, 480)
		side := rects["#f1f5f9"]
		main := rects["#fef3c7"]

		// 600px = 450pt
		if math.Abs(side.H-450) > 1.5 {
			t.Fatalf("sidebar height=%.2fpt, want 450pt (600px)", side.H)
		}

		if math.Abs(main.H-450) > 1.5 {
			t.Fatalf("content height=%.2fpt, want 450pt (600px)", main.H)
		}

		if math.Abs(side.W-165) > 1.5 || math.Abs(main.W-555) > 1.5 {
			t.Fatalf("widths=(%.2f, %.2f), want (165, 555)", side.W, main.W)
		}
	})
}

func TestGridTemplateAreasMultiColumnPageNoOverlap(t *testing.T) {
	t.Parallel()

	// Models a Wikipedia Vector 2022 style page shell with header, left sidebar,
	// toolbar, main content, right sidebar (min-content), and an auto-placed
	// element appearing earlier in DOM order.
	doc := `<style>
		:root { --sidebar-w: 180px; --max-content: 520px; }
		* { box-sizing: border-box; }
		body { margin: 0; }
		.shell {
			display: grid;
			width: 960px;
			column-gap: 20px;
			grid-template-columns: var(--sidebar-w) minmax(0, var(--max-content)) min-content;
			grid-template-areas:
				"header header header"
				"left   toolbar right"
				"left   main    right";
		}
		.auto-footer { background: #f3e8ff; height: 30px; }
		.header { grid-area: header; background: #fee2e2; height: 40px; }
		.left { grid-area: left; background: #dcfce7; height: 200px; }
		.toolbar { grid-area: toolbar; background: #fef9c3; height: 32px; }
		.main { grid-area: main; background: #dbeafe; height: 240px; }
		.right { grid-area: right; background: #fce7f3; width: 160px; height: 180px; }
	</style>
	<div class="shell">
		<div class="auto-footer">Footer</div>
		<header class="header">Header</header>
		<nav class="left">Contents</nav>
		<div class="toolbar">Article Talk Read Edit</div>
		<main class="main">Main article content paragraph</main>
		<aside class="right">Appearance</aside>
	</div>`

	rects := gridTestColorRects(t, doc, 720, 600)
	header := rects["#fee2e2"]
	left := rects["#dcfce7"]
	toolbar := rects["#fef9c3"]
	main := rects["#dbeafe"]
	right := rects["#fce7f3"]
	footer := rects["#f3e8ff"]

	// Header spans full width (960px = 720pt) at top.
	if math.Abs(header.Y) > 1.5 || header.W < 650 {
		t.Fatalf("header rect=%+v, want full-width at y=0", header)
	}

	// Left sidebar: 180px = 135pt, starts below header.
	if math.Abs(left.X) > 1.5 || math.Abs(left.W-135) > 1.5 || left.Y < header.Y+header.H-1 {
		t.Fatalf("left rect=%+v, want x=0 w=135 y>=%.1f", left, header.Y+header.H)
	}

	// Main & toolbar get full minmax(0, 520px) = 390pt, starting after left + 20px gap (150pt).
	if math.Abs(main.X-150) > 1.5 || math.Abs(main.W-390) > 1.5 {
		t.Fatalf("main rect=%+v, want x=150 w=390", main)
	}

	if math.Abs(toolbar.X-150) > 1.5 || math.Abs(toolbar.W-390) > 1.5 {
		t.Fatalf("toolbar rect=%+v, want x=150 w=390", toolbar)
	}

	// Main must sit below toolbar (zero vertical overlap).
	if main.Y < toolbar.Y+toolbar.H-1 {
		t.Fatalf("main (y=%.1f) overlaps toolbar (bottom=%.1f)", main.Y, toolbar.Y+toolbar.H)
	}

	// Right sidebar starts after main + 20px gap (150 + 390 + 15 = 555pt) and does not overlap main or toolbar.
	if math.Abs(right.X-555) > 1.5 || math.Abs(right.W-120) > 1.5 {
		t.Fatalf("right rect=%+v, want x=555 w=120", right)
	}

	if right.X < main.X+main.W-1 {
		t.Fatalf("right (x=%.1f) overlaps main (right=%.1f)", right.X, main.X+main.W)
	}

	// Auto-placed footer must not steal (0,0) from header; it lands below the named areas.
	if footer.Y < main.Y+main.H-1 {
		t.Fatalf("auto-placed footer (y=%.1f) overlapped named areas (bottom=%.1f)", footer.Y, main.Y+main.H)
	}
}

type testRect struct {
	X, Y, W, H float64
}

func gridTestColorRects(t *testing.T, doc string, w, h float64) map[string]testRect {
	t.Helper()

	root, err := html.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	var sheets []*css.Stylesheet

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Name == "style" {
			var txt string
			for _, c := range n.Children {
				if c.Type == html.TextNode {
					txt += c.Text
				}
			}

			s, err := css.Parse(txt)
			if err != nil {
				t.Fatal(err)
			}

			sheets = append(sheets, s)
		}

		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)

	res, err := Layout(root, Options{
		Width: w, Height: h, Sheets: sheets, Media: "screen", Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	out := make(map[string]testRect)

	for _, op := range res.Ops {
		if op.Kind != OpFillRect {
			continue
		}

		hex := rgbToHex(op.R, op.G, op.B)
		out[hex] = testRect{X: op.X, Y: op.Y, W: op.W, H: op.H}
	}

	return out
}

func rgbToHex(r, g, b float64) string {
	const digits = "0123456789abcdef"

	rv := uint8(math.Round(r * 255))
	gv := uint8(math.Round(g * 255))
	bv := uint8(math.Round(b * 255))

	return string([]byte{
		'#',
		digits[rv>>4], digits[rv&15],
		digits[gv>>4], digits[gv&15],
		digits[bv>>4], digits[bv&15],
	})
}
