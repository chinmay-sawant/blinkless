package layout_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// pipelineOnce runs one parse, cascade and layout of src and returns the
// number of display operations, so a benchmark cannot pass on an empty page.
func pipelineOnce(b *testing.B, src []byte) int {
	b.Helper()

	tree, err := html.Parse(src)
	if err != nil {
		b.Fatal(err)
	}

	styled, err := css.Apply(b.Context(), tree, css.Options{WidthPx: 800, HeightPx: 600, Media: "screen"})
	if err != nil {
		b.Fatal(err)
	}

	disp, err := layout.DisplayList(b.Context(), styled)
	if err != nil {
		b.Fatal(err)
	}

	return len(disp.Ops)
}

// benchPipeline measures the full pipeline for one document.
func benchPipeline(b *testing.B, src string) {
	b.Helper()

	data := []byte(src)

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		if pipelineOnce(b, data) == 0 {
			b.Fatal("pipeline produced no operations")
		}
	}
}

// articlePage is a text-heavy document: headings, long wrapping paragraphs
// with inline links and emphasis, and lists. It covers inline layout and text
// shaping, which the invoice benchmarks barely touch.
func articlePage() string {
	const sentence = `The quick brown fox jumps over the lazy dog while <a href="#n">a link</a> ` +
		`and <em>some emphasis</em> keep the inline formatting busy, so the line breaker has real work. `

	var page strings.Builder

	page.WriteString(`<style>
		body { margin: 0; font-family: serif; font-size: 11pt; line-height: 1.5 }
		article { padding: 24px; max-width: 700px }
		h1 { font-size: 24pt; margin: 0 0 12px }
		h2 { font-size: 16pt; margin: 20px 0 8px }
		p { margin: 0 0 10px; text-align: justify }
		a { color: #0645ad; text-decoration: underline }
		ul { margin: 0 0 10px; padding-left: 24px }
		li { margin: 2px 0 }
	</style><article><h1>A long article</h1>`)

	for section := range 12 {
		fmt.Fprintf(&page, `<h2>Section %d</h2>`, section)

		for range 5 {
			page.WriteString(`<p>`)
			page.WriteString(strings.Repeat(sentence, 5))
			page.WriteString(`</p>`)
		}

		page.WriteString(`<ul>`)

		for item := range 6 {
			fmt.Fprintf(&page, `<li>List item %d with <strong>bold</strong> text and a <a href="#i">link</a>.</li>`, item)
		}

		page.WriteString(`</ul>`)
	}

	page.WriteString(`</article>`)

	return page.String()
}

// dashboardPage is a flex-wrap grid of cards, each holding a small CSS grid of
// statistics and a fixed-size button. It covers flex, grid, borders and
// backgrounds.
func dashboardPage() string {
	var page strings.Builder

	page.WriteString(`<style>
		body { margin: 0; font-family: sans-serif; font-size: 10pt; background: #f4f4f8 }
		.board { display: flex; flex-wrap: wrap; gap: 12px; padding: 16px }
		.card { flex: 1 1 220px; max-width: 360px; background: #fff; border: 1px solid #d0d0d8;
			border-radius: 8px; padding: 12px; box-shadow: 0 1px 3px rgba(0,0,0,.15) }
		.card h3 { margin: 0 0 8px; font-size: 12pt }
		.stats { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 6px }
		.stat { background: #eef; padding: 4px 6px; border-radius: 4px }
		.row { display: flex; align-items: center; margin-top: 8px }
		.row .grow { flex: 1 }
		.btn { flex: 0 0 64px; background: #2563eb; color: #fff; text-align: center; padding: 4px; border-radius: 4px }
	</style><div class="board">`)

	for card := range 60 {
		fmt.Fprintf(&page, `<div class="card"><h3>Service %d</h3><div class="stats">`, card)

		for stat := range 6 {
			fmt.Fprintf(&page, `<div class="stat">m%d: %d</div>`, stat, card*stat)
		}

		page.WriteString(`</div><div class="row"><span class="grow">status ok</span><span class="btn">Open</span></div></div>`)
	}

	page.WriteString(`</div>`)

	return page.String()
}

// BenchmarkPipelineArticle measures a text-heavy page end to end.
func BenchmarkPipelineArticle(b *testing.B) { benchPipeline(b, articlePage()) }

// BenchmarkPipelineDashboard measures a flex and grid card board end to end.
func BenchmarkPipelineDashboard(b *testing.B) { benchPipeline(b, dashboardPage()) }

// scaleSizes are the item counts the scaling benchmarks run at. A linear path
// grows about tenfold per step; a quadratic one grows about a hundredfold, so a
// regression to quadratic shows up as a jump between sub-benchmarks.
var scaleSizes = []int{1000, 10000, 50000}

// benchScale runs build(n) end to end for every size in scaleSizes.
func benchScale(b *testing.B, build func(n int) string) {
	b.Helper()

	for _, n := range scaleSizes {
		src := []byte(build(n))

		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				pipelineOnce(b, src)
			}
		})
	}
}

// BenchmarkScaleFlexWrap lays out N empty items in one wrapping flex line.
func BenchmarkScaleFlexWrap(b *testing.B) {
	benchScale(b, func(n int) string {
		return `<style>.row{display:flex;flex-wrap:wrap;width:800px}.i{width:10px;height:10px}</style>` +
			`<div class="row">` + strings.Repeat(`<div class="i"></div>`, n) + `</div>`
	})
}

// BenchmarkScaleAnimationNames resolves an animation-name list of N names.
func BenchmarkScaleAnimationNames(b *testing.B) {
	benchScale(b, func(n int) string {
		names := make([]string, n)
		for i := range names {
			names[i] = "a" + strconv.Itoa(i)
		}

		return `<style>.x{width:10px;height:10px;animation-name:` + strings.Join(names, ",") +
			`;animation-duration:1s}</style><div class="x"></div>`
	})
}

// BenchmarkScaleAvoidShortLastLine wraps one N-word paragraph that holds a link
// with text-wrap-style: avoid-short-last-line.
func BenchmarkScaleAvoidShortLastLine(b *testing.B) {
	benchScale(b, func(n int) string {
		return `<style>body{margin:0;width:600px}</style><p style="text-wrap-style:avoid-short-last-line">` +
			strings.Repeat("word ", n/2) + `<a href="#">link</a> ` + strings.Repeat("word ", n/2) + `</p>`
	})
}

// BenchmarkScaleLongParagraph wraps one N-word paragraph that holds a link,
// with no text-wrap property, to separate plain inline layout from the
// avoid-short-last-line search.
func BenchmarkScaleLongParagraph(b *testing.B) {
	benchScale(b, func(n int) string {
		return `<style>body{margin:0;width:600px}</style><p>` +
			strings.Repeat("word ", n/2) + `<a href="#">link</a> ` + strings.Repeat("word ", n/2) + `</p>`
	})
}

// BenchmarkScaleBreakableTokens wraps N unbreakable tokens that are each wider
// than the line, so every token is split in the middle with overflow-wrap.
func BenchmarkScaleBreakableTokens(b *testing.B) {
	token := strings.Repeat("x", 90)

	for _, n := range []int{500, 2000, 8000} {
		src := []byte(`<style>body{margin:0;width:200px;overflow-wrap:anywhere}</style><p>` +
			strings.Repeat(token+" ", n) + `</p>`)

		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				pipelineOnce(b, src)
			}
		})
	}
}

// BenchmarkScaleFosterParent parses and lays out a table followed by N stray
// divs, which the parser must foster-parent before the table.
func BenchmarkScaleFosterParent(b *testing.B) {
	benchScale(b, func(n int) string {
		return `<table><tr><td>cell</td></tr>` + strings.Repeat(`<div>x</div>`, n)
	})
}
