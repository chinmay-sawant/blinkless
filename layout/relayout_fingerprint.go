package layout

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"weak"

	"github.com/chinmay-sawant/blinkless/css"
	icss "github.com/chinmay-sawant/blinkless/internal/css"
	ihtml "github.com/chinmay-sawant/blinkless/internal/html"
	ilayout "github.com/chinmay-sawant/blinkless/internal/layout"
	"github.com/chinmay-sawant/blinkless/internal/pubstate"
)

// relayoutFingerprintCap bounds the no-op fingerprint cache: one entry per
// patched element of a retained result. Weak keys do not keep the result or
// document alive; clearing on overflow also bounds dead keys.
const relayoutFingerprintCap = 1024

var (
	relayoutFingerprintMu sync.Mutex
	relayoutFingerprints  = make(map[relayoutFingerprintKey]string)
)

// relayoutFingerprintKey identifies one patchable element: the retained result
// it patches (shared by an adopted patch display), the styled document holding
// the edited tree, and the element id.
type relayoutFingerprintKey struct {
	result   weak.Pointer[ilayout.Result]
	document weak.Pointer[css.Document]
	element  string
}

// relayoutSubtreeFingerprint hashes the inputs a plain element patch reads:
// the viewport, the media, and the pseudo-class state, plus the subtree text
// and the attributes that can reach the cascade or the paint. An attribute the
// cascade ignores for this subtree (title, aria, or data storage no selector
// names and no attr() call reads) is left out, so editing it keeps the
// fingerprint and the patch returns prev unchanged.
func relayoutSubtreeFingerprint(styled pubstate.Styled, node *ihtml.Node) string {
	var fingerprint strings.Builder

	fingerprint.WriteString(strconv.Itoa(styled.WidthPx))
	fingerprint.WriteByte('|')
	fingerprint.WriteString(strconv.Itoa(styled.HeightPx))
	fingerprint.WriteByte('|')
	fingerprint.WriteString(styled.Media)
	fingerprint.WriteByte('|')
	fingerprint.WriteString(styled.State.Focus)
	fingerprint.WriteByte('|')
	fingerprint.WriteString(styled.State.Hover)
	fingerprint.WriteByte('|')
	fingerprint.WriteString(styled.State.Active)
	fingerprint.WriteByte('|')

	useAttrs := relayoutSheetsUseAttrs(styled.Sheets)
	writeRelayoutSubtree(&fingerprint, node, useAttrs, false)

	return fingerprint.String()
}

// writeRelayoutSubtree hashes one subtree in document order. Text nodes hash
// their content; other nodes hash their tag and their relevant attributes.
// Comments and doctypes hash nothing: they never reach paint.
func writeRelayoutSubtree(builder *strings.Builder, node *ihtml.Node, useAttrs, inSVG bool) {
	if node == nil {
		return
	}

	if node.Type == ihtml.TextNode {
		builder.WriteString("t:")
		builder.WriteString(node.Text)
		builder.WriteByte(';')

		return
	}

	if node.Type != ihtml.ElementNode {
		return
	}

	svg := inSVG || node.Name == "svg"

	builder.WriteString("e:")
	builder.WriteString(node.Name)
	builder.WriteByte(';')

	if node.HasAttrs() {
		var stackNames [8]string

		names := stackNames[:0]
		if count := node.AttrCount(); count > len(stackNames) {
			names = make([]string, 0, count)
		}

		node.ForEachAttr(func(name, _ string) {
			if relayoutAttrRelevant(name, useAttrs, svg) {
				names = append(names, name)
			}
		})

		slices.Sort(names)

		for _, name := range names {
			builder.WriteString(name)
			builder.WriteByte('=')
			builder.WriteString(node.AttrExact(name))
			builder.WriteByte(';')
		}
	}

	for _, child := range node.Children {
		writeRelayoutSubtree(builder, child, useAttrs, svg)
	}
}

// relayoutAttrRelevant reports whether an attribute can reach the cascade or
// the paint of the subtree. Attribute selectors and attr() calls force every
// attribute to count, and inline SVG paint reads any presentation attribute.
// Otherwise only the layout-read attributes count: id, class, inline style,
// image and link targets, form and table geometry, and the two data attributes
// the engine reads. Title, aria, and other data storage stay out, so editing
// them keeps the fingerprint.
func relayoutAttrRelevant(name string, useAttrs, inSVG bool) bool {
	if useAttrs || inSVG {
		return true
	}

	switch strings.ToLower(name) {
	case "id", "class", "style",
		"src", "srcset", "sizes", "href", "alt",
		"width", "height", "value", "type", "min", "max",
		"checked", "selected", "rows", "placeholder",
		"colspan", "rowspan", "start",
		"hidden", "open", "disabled", "readonly", "multiple",
		"data-action", "data-gowk-anon":
		return true
	default:
		return false
	}
}

// relayoutSheetsUseAttrs reports whether any sheet can match on attributes:
// an attribute selector anywhere (including inside :has, :is, and :not), or
// an attr() call in a declaration value. When true the fingerprint keeps
// every attribute; otherwise the ignored ones drop out.
func relayoutSheetsUseAttrs(sheets []*icss.Stylesheet) bool {
	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		for ruleIndex := range sheet.Rules {
			if ruleUsesAttrs(&sheet.Rules[ruleIndex]) {
				return true
			}
		}

		if sheetKeyframesUseAttrs(sheet) {
			return true
		}
	}

	return false
}

// ruleUsesAttrs reports whether a rule's selectors or declarations read an
// attribute.
func ruleUsesAttrs(rule *icss.Rule) bool {
	for _, selector := range rule.Selectors {
		if selectorUsesAttrs(selector) {
			return true
		}
	}

	for _, decl := range rule.Decls {
		if declValueUsesAttr(decl) {
			return true
		}
	}

	return false
}

// sheetKeyframesUseAttrs reports whether a keyframe declaration reads an
// attribute through attr().
func sheetKeyframesUseAttrs(sheet *icss.Stylesheet) bool {
	for _, keyframes := range sheet.Keyframes {
		for _, frame := range keyframes.Keyframes {
			for _, decl := range frame.Declarations {
				if declValueUsesAttr(decl) {
					return true
				}
			}
		}
	}

	return false
}

// declValueUsesAttr reports whether a declaration value calls attr().
func declValueUsesAttr(decl icss.Declaration) bool {
	return strings.Contains(strings.ToLower(decl.Value), "attr(")
}

// selectorUsesAttrs reports whether a selector names an attribute, including
// inside its pseudo-class arguments.
func selectorUsesAttrs(selector icss.Selector) bool {
	for _, part := range selector.Parts {
		if len(part.Attrs) > 0 {
			return true
		}

		for _, pseudo := range part.Pseudos {
			if pseudoUsesAttrs(pseudo) {
				return true
			}
		}
	}

	return false
}

// pseudoUsesAttrs reports whether a pseudo-class argument names an attribute.
func pseudoUsesAttrs(pseudo icss.PseudoClass) bool {
	for _, has := range pseudo.Has {
		for _, part := range has.Parts {
			if len(part.Attrs) > 0 {
				return true
			}

			for _, inner := range part.Pseudos {
				if pseudoUsesAttrs(inner) {
					return true
				}
			}
		}
	}

	for _, inner := range pseudo.Is {
		if selectorUsesAttrs(inner) {
			return true
		}
	}

	for _, inner := range pseudo.Not {
		if selectorUsesAttrs(inner) {
			return true
		}
	}

	return false
}

// relayoutFingerprintHit reports whether the fingerprint matches the last
// successful patch of the same retained result, document, and element.
func relayoutFingerprintHit(prev *Display, doc *css.Document, elementID, fingerprint string) bool {
	key := relayoutFingerprintKey{result: weak.Make(prev.result), document: weak.Make(doc), element: elementID}

	relayoutFingerprintMu.Lock()
	defer relayoutFingerprintMu.Unlock()

	previous, ok := relayoutFingerprints[key]

	return ok && previous == fingerprint
}

// relayoutStoreFingerprint remembers the fingerprint of a successful patch.
func relayoutStoreFingerprint(prev *Display, doc *css.Document, elementID, fingerprint string) {
	key := relayoutFingerprintKey{result: weak.Make(prev.result), document: weak.Make(doc), element: elementID}

	relayoutFingerprintMu.Lock()
	defer relayoutFingerprintMu.Unlock()

	if len(relayoutFingerprints) >= relayoutFingerprintCap {
		clear(relayoutFingerprints)
	}

	relayoutFingerprints[key] = fingerprint
}
