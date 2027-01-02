package layout

import (
	"hash/maphash"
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
	relayoutFingerprints  = make(map[relayoutFingerprintKey]uint64)

	relayoutSheetCacheMu sync.Mutex
	relayoutSheetCache   = make(map[weak.Pointer[icss.Stylesheet]]relayoutSheetSummary)

	// relayoutFingerprintSeed keys the fingerprint hash for this process.
	relayoutFingerprintSeed = maphash.MakeSeed()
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
// the viewport, the media, and the pseudo-class state, the subtree text and
// the attributes that can reach the cascade or the paint, and the context the
// selectors can see around the subtree. An attribute the cascade ignores for
// this subtree (title, aria, or data storage no selector names and no attr()
// call reads) is left out, so editing it keeps the fingerprint and the patch
// returns prev unchanged.
//
// The context is the ancestor chain always, since a descendant selector or an
// inherited property reads it; the siblings at every level when a selector can
// read them (+, ~, :nth-*, :first-*, :last-*, :only-*); and the whole document
// when a selector uses :has(), which can look at any descendant of an ancestor.
//
// The result is a 64-bit hash, so the cache keeps eight bytes per element
// instead of the whole subtree text. A collision would return a stale display
// and has probability 2^-64 per compare.
func relayoutSubtreeFingerprint(styled pubstate.Styled, node *ihtml.Node) uint64 {
	var hash maphash.Hash

	hash.SetSeed(relayoutFingerprintSeed)

	for _, field := range [...]string{
		strconv.Itoa(styled.WidthPx), strconv.Itoa(styled.HeightPx), styled.Media,
		styled.State.Focus, styled.State.Hover, styled.State.Active,
	} {
		hash.WriteString(field)
		hash.WriteByte('|')
	}

	summary := relayoutSheetsSummary(styled.Sheets)
	useAttrs := summary.useAttrs
	need := summary.context

	if need.whole {
		hash.WriteString("doc:")
		writeRelayoutSubtree(&hash, styled.Root, useAttrs, false)
		hash.WriteByte('|')
	} else {
		writeRelayoutContext(&hash, node, useAttrs, need.siblings)
	}

	hash.WriteString("self:")
	writeRelayoutSubtree(&hash, node, useAttrs, false)

	return hash.Sum64()
}

// relayoutContext says which surroundings of a subtree the selectors can read.
type relayoutContext struct {
	siblings bool // a sibling combinator or a structural pseudo-class
	whole    bool // :has(), which can read any descendant of an ancestor
}

// relayoutSheetSummary caches the fingerprint inputs derived from one
// immutable stylesheet: whether any rule reads attributes, and how much
// surrounding tree context its selectors can observe.
type relayoutSheetSummary struct {
	useAttrs bool
	context  relayoutContext
}

// relayoutSheetsSummary combines the per-sheet summaries across sheets in one
// pass, short-circuiting once both full-document context and attribute reads
// are required.
func relayoutSheetsSummary(sheets []*icss.Stylesheet) relayoutSheetSummary {
	var combined relayoutSheetSummary

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		summary := relayoutSheetInfo(sheet)
		combined.useAttrs = combined.useAttrs || summary.useAttrs
		combined.context.siblings = combined.context.siblings || summary.context.siblings
		combined.context.whole = combined.context.whole || summary.context.whole

		if combined.useAttrs && combined.context.whole {
			return combined
		}
	}

	return combined
}

// relayoutSheetInfo returns the cached summary for sheet or scans it once.
func relayoutSheetInfo(sheet *icss.Stylesheet) relayoutSheetSummary {
	key := weak.Make(sheet)

	relayoutSheetCacheMu.Lock()
	summary, ok := relayoutSheetCache[key]
	relayoutSheetCacheMu.Unlock()

	if ok {
		return summary
	}

	summary = scanRelayoutSheet(sheet)

	relayoutSheetCacheMu.Lock()
	if len(relayoutSheetCache) >= relayoutFingerprintCap {
		clear(relayoutSheetCache)
	}

	relayoutSheetCache[key] = summary
	relayoutSheetCacheMu.Unlock()

	return summary
}

// scanRelayoutSheet extracts both attribute usage and selector context from one
// stylesheet in a single pass over its rules.
func scanRelayoutSheet(sheet *icss.Stylesheet) relayoutSheetSummary {
	var summary relayoutSheetSummary

	for ruleIndex := range sheet.Rules {
		rule := &sheet.Rules[ruleIndex]

		for _, selector := range rule.Selectors {
			if !summary.context.whole {
				noteSelectorContext(selector.Parts, &summary.context)
			}

			if !summary.useAttrs && selectorUsesAttrs(selector) {
				summary.useAttrs = true
			}
		}

		if !summary.useAttrs {
			for _, decl := range rule.Decls {
				if declValueUsesAttr(decl) {
					summary.useAttrs = true

					break
				}
			}
		}

		if summary.useAttrs && summary.context.whole {
			return summary
		}
	}

	if !summary.useAttrs && sheetKeyframesUseAttrs(sheet) {
		summary.useAttrs = true
	}

	return summary
}

// noteSelectorContext adds what one selector reads to need, including the
// selectors nested in :is(), :where() and :not().
func noteSelectorContext(parts []icss.SelectorPart, need *relayoutContext) {
	for _, part := range parts {
		if part.Combinator == "+" || part.Combinator == "~" {
			need.siblings = true
		}

		for _, pseudo := range part.Pseudos {
			switch {
			case len(pseudo.Has) > 0 || pseudo.Name == "has" || pseudo.Name == "focus-within" || pseudo.Name == "empty":
				need.whole = true
			case strings.HasPrefix(pseudo.Name, "nth-"), strings.HasPrefix(pseudo.Name, "first-"),
				strings.HasPrefix(pseudo.Name, "last-"), strings.HasPrefix(pseudo.Name, "only-"):
				need.siblings = true
			}

			for _, inner := range pseudo.Is {
				noteSelectorContext(inner.Parts, need)
			}

			for _, inner := range pseudo.Not {
				noteSelectorContext(inner.Parts, need)
			}
		}
	}
}

// writeRelayoutContext hashes what surrounds node: every ancestor's tag and
// relevant attributes, and, when siblings is set, the tag and relevant
// attributes of every child of each ancestor (shallow, so the cost is the
// number of siblings along the path, not the size of the page).
func writeRelayoutContext(hash *maphash.Hash, node *ihtml.Node, useAttrs, siblings bool) {
	for cur := node.Parent; cur != nil; cur = cur.Parent {
		hash.WriteString("a:")
		writeRelayoutElementHead(hash, cur, useAttrs, false)
	}

	if !siblings {
		return
	}

	for cur := node; cur != nil && cur.Parent != nil; cur = cur.Parent {
		hash.WriteString("s:")

		for _, sibling := range cur.Parent.Children {
			if sibling == cur {
				hash.WriteString("*;")

				continue
			}

			writeRelayoutElementHead(hash, sibling, useAttrs, false)
		}
	}
}

// writeRelayoutSubtree hashes one subtree in document order. Text nodes hash
// their content; other nodes hash their tag and their relevant attributes.
// Comments and doctypes hash nothing: they never reach paint.
func writeRelayoutSubtree(builder *maphash.Hash, node *ihtml.Node, useAttrs, inSVG bool) {
	if node == nil {
		return
	}

	if node.Type == ihtml.TextNode {
		builder.WriteString("t:")
		writeRelayoutLenPrefixed(builder, node.Text)

		return
	}

	if node.Type != ihtml.ElementNode {
		return
	}

	svg := inSVG || node.Name == "svg"

	writeRelayoutElementHead(builder, node, useAttrs, svg)

	for _, child := range node.Children {
		writeRelayoutSubtree(builder, child, useAttrs, svg)
	}

	builder.WriteString("/e;")
}

// writeRelayoutElementHead hashes an element's tag and its relevant attributes,
// without its children.
func writeRelayoutElementHead(builder *maphash.Hash, node *ihtml.Node, useAttrs, inSVG bool) {
	if node.Type != ihtml.ElementNode {
		return
	}

	svg := inSVG || node.Name == "svg"

	builder.WriteString("e:")
	writeRelayoutLenPrefixed(builder, node.Name)

	if !node.HasAttrs() {
		return
	}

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
		writeRelayoutLenPrefixed(builder, name)
		builder.WriteByte('=')
		writeRelayoutLenPrefixed(builder, node.AttrExact(name))
	}
}

// writeRelayoutLenPrefixed writes a length-prefixed string so text or attribute
// values containing delimiters cannot spoof element boundaries or attributes.
func writeRelayoutLenPrefixed(builder *maphash.Hash, value string) {
	var buf [20]byte

	builder.Write(strconv.AppendInt(buf[:0], int64(len(value)), 10))
	builder.WriteByte(':')
	builder.WriteString(value)
	builder.WriteByte(';')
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
		"hidden", "open", "disabled", "readonly", "multiple", "size", "label",
		"data-action", "data-gowk-anon":
		return true
	default:
		return false
	}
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

// declValueUsesAttr reports whether a declaration value calls attr(), using a
// zero-allocation ASCII case-insensitive scan.
func declValueUsesAttr(decl icss.Declaration) bool {
	value := decl.Value
	for i := 0; i+5 <= len(value); i++ {
		if value[i]|0x20 == 'a' &&
			value[i+1]|0x20 == 't' &&
			value[i+2]|0x20 == 't' &&
			value[i+3]|0x20 == 'r' &&
			value[i+4] == '(' {
			return true
		}
	}

	return false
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
func relayoutFingerprintHit(prev *Display, doc *css.Document, elementID string, fingerprint uint64) bool {
	key := relayoutFingerprintKey{result: weak.Make(prev.result), document: weak.Make(doc), element: elementID}

	relayoutFingerprintMu.Lock()
	defer relayoutFingerprintMu.Unlock()

	previous, ok := relayoutFingerprints[key]

	return ok && previous == fingerprint
}

// relayoutStoreFingerprint remembers the fingerprint of a successful patch.
func relayoutStoreFingerprint(prev *Display, doc *css.Document, elementID string, fingerprint uint64) {
	key := relayoutFingerprintKey{result: weak.Make(prev.result), document: weak.Make(doc), element: elementID}

	relayoutFingerprintMu.Lock()
	defer relayoutFingerprintMu.Unlock()

	if len(relayoutFingerprints) >= relayoutFingerprintCap {
		clear(relayoutFingerprints)
	}

	relayoutFingerprints[key] = fingerprint
}

// relayoutInvalidateResult drops every cached no-op fingerprint for prev's
// retained result so an in-place patch outside RelayoutElement cannot leave
// stale fingerprints behind. The patched boxes and operations are no longer
// what the result's reuse records describe, so those go too.
func relayoutInvalidateResult(prev *Display) {
	if prev == nil || prev.result == nil {
		return
	}

	prev.result.DropReuse()

	target := weak.Make(prev.result)

	relayoutFingerprintMu.Lock()
	defer relayoutFingerprintMu.Unlock()

	for key := range relayoutFingerprints {
		if key.result == target {
			delete(relayoutFingerprints, key)
		}
	}
}
