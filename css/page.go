package css

import icss "github.com/chinmay-sawant/blinkless/internal/css"

// PageStyle stores unnamed @page declarations (margin and size).
type PageStyle = icss.PageStyle

// PageRule is one @page block (unnamed, :first, :left, :right, or a named page)
// plus any @top-*/@bottom-* margin-box content strings.
type PageRule = icss.PageRule

// PageMarginBoxes holds lite @page margin-box content strings.
type PageMarginBoxes = icss.PageMarginBoxes

// PageRules returns all @page rules collected across the document's stylesheets
// in cascade order. Any legacy unnamed sheet.Page entry is normalized into an
// unnamed PageRule ahead of sheet.Pages.
func (d *Document) PageRules() []PageRule {
	if d == nil || len(d.sheets) == 0 {
		return nil
	}

	return pageRulesFromSheets(d.sheets)
}

func pageRulesFromSheets(sheets []*icss.Stylesheet) []PageRule {
	var rules []PageRule

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		if sheet.Page != nil && (sheet.Page.Margin != "" || sheet.Page.Size != "") {
			rules = append(rules, PageRule{
				Sel:    "",
				Margin: sheet.Page.Margin,
				Size:   sheet.Page.Size,
			})
		}

		rules = append(rules, sheet.Pages...)
	}

	return rules
}
