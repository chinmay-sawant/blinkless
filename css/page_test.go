package css_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

func TestDocumentPageRulesAndMetadata(t *testing.T) {
	t.Parallel()

	src := `<!DOCTYPE html><html lang="en-US"><head><title>  Quarterly   Report </title><style>
		@page { size: A4; margin: 12mm; @top-center { content: "Header"; } }
		@page :first { margin: 20mm; }
		h1 { bookmark-state: closed; }
		p.bm { bookmark-level: 2; bookmark-label: "Custom"; }
	</style></head><body><h1>Intro</h1><p class="bm">Body</p></body></html>`

	doc, err := html.Parse([]byte(src))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	if got := doc.Lang(); got != "en-US" {
		t.Fatalf("Lang = %q, want en-US", got)
	}

	if got := doc.Title(); got != "  Quarterly   Report " {
		t.Fatalf("Title = %q", got)
	}

	var sawInlineRules int

	styled, err := css.Apply(t.Context(), doc, css.Options{
		WidthPx:  794,
		HeightPx: 1123,
		Media:    "print",
		PageBoxViewport: func(rules []css.PageRule) (float64, float64) {
			sawInlineRules = len(rules)

			return 520, 760
		},
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}

	if sawInlineRules == 0 {
		t.Fatal("PageBoxViewport did not receive inline @page rules")
	}

	rules := styled.PageRules()
	if len(rules) < 2 {
		t.Fatalf("PageRules len = %d, want >= 2", len(rules))
	}

	var sawTopCenter, sawFirst bool

	for _, rule := range rules {
		if rule.Boxes.TopCenter == "Header" {
			sawTopCenter = true
		}

		if rule.Sel == ":first" && rule.Margin == "20mm" {
			sawFirst = true
		}
	}

	if !sawTopCenter || !sawFirst {
		t.Fatalf("unexpected PageRules: %+v", rules)
	}

	disp, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		IncludePagination: true,
	})
	if err != nil {
		t.Fatalf("DisplayListOptions: %v", err)
	}
	defer disp.Release()

	var sawH1, sawCustom bool

	for _, box := range disp.Pagination.Boxes {
		if box.Tag == "h1" && box.HeadingText == "Intro" && box.BookmarkStateClosed {
			sawH1 = true
		}

		if box.Tag == "p" && box.BookmarkLevelSet && box.BookmarkLevel == 2 &&
			box.BookmarkLabelSet && box.BookmarkLabel == "Custom" {
			sawCustom = true
		}
	}

	if !sawH1 || !sawCustom {
		t.Fatalf("missing expected PrintBox bookmark metadata: sawH1=%v sawCustom=%v", sawH1, sawCustom)
	}
}
