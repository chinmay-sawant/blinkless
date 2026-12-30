package layout

import (
	"strings"
	"sync"
)

// CSS drops an invalid declaration when the sheet is parsed, so it can never
// win the cascade. The winner map keeps one value per property, so the check
// has to run before a candidate replaces a winner: otherwise a later invalid
// declaration erases an earlier valid one that the applier can no longer see.
//
// supportedDeclaration models the grammar for many properties by hand and
// accepts the rest. cascadeCandidateValid closes that gap for every property
// that has an applier by asking the applier itself: a value is valid when it
// changes a style it is applied to.

type candidateKey struct{ prop, winner, value string }

const (
	maxCandidateMemoEntries = 8192
	probeViewportWidth      = 600
	probeFontSize           = 16
)

var (
	candidateMemoMu sync.RWMutex
	candidateMemo   = map[candidateKey]bool{}
)

// cascadeCandidateValid reports whether value may replace the current winner
// winner for prop. It is true for custom properties, CSS-wide keywords,
// var() values, deferred forms, and properties no applier owns.
func cascadeCandidateValid(prop, winner, value string) bool {
	// A leading NUL marks a private cascade sentinel (see style_all.go).
	if winner == value || strings.HasPrefix(prop, "--") ||
		strings.HasPrefix(value, "\x00") || strings.HasPrefix(winner, "\x00") {
		return true
	}

	trimmed := strings.TrimSpace(value)
	// color: currentColor means inherit. It changes nothing without a parent,
	// so trying it on a blank style would wrongly call it ignored.
	if prop == "color" && isCurrentColor(trimmed) {
		return true
	}

	if cssWideKeyword(trimmed) || containsVarFunc(trimmed) ||
		strings.HasPrefix(trimmed, maskShorthandDeferredPrefix) ||
		strings.HasPrefix(trimmed, maskBorderDeferredPrefix) ||
		containsVarFunc(winner) {
		return true
	}

	key := candidateKey{prop: prop, winner: winner, value: value}

	candidateMemoMu.RLock()
	verdict, ok := candidateMemo[key]
	candidateMemoMu.RUnlock()

	if ok {
		return verdict
	}

	verdict = cascadeCandidateValidUncached(prop, winner, value)

	candidateMemoMu.Lock()
	if len(candidateMemo) >= maxCandidateMemoEntries {
		clear(candidateMemo)
	}

	candidateMemo[key] = verdict
	candidateMemoMu.Unlock()

	return verdict
}

// applyToScratch runs the applier for prop on style and reports whether any
// style group owns the property.
func applyToScratch(style *ResolvedStyle, prop, value string) bool {
	effectiveProp := normalizeVendorPrefix(prop)

	effectiveValue := value
	if effectiveProp != prop {
		effectiveValue = remapWebkitValue(prop, value)
	}

	effectiveValue = usedViewportUnits(effectiveProp, effectiveValue, probeViewportWidth, probeViewportWidth)

	// Percentages and em units resolve against these; a zero base would
	// collapse them to the blank style and make a valid value look ignored.
	ctx := styleContext{viewportW: probeViewportWidth}

	for _, group := range styleGroups {
		if group(style, effectiveProp, effectiveValue, probeFontSize, &ctx, nil, false) {
			return true
		}
	}

	return false
}

// cascadeCandidateValidUncached applies the candidate on a blank style and on
// a style that already holds the winner. Any change proves the value parsed.
// No change on both means the applier ignored it, or the value equals what is
// already there; keeping the winner is correct in both cases.
func cascadeCandidateValidUncached(prop, winner, value string) bool {
	var blank, blankWith ResolvedStyle

	if !applyToScratch(&blankWith, prop, value) {
		// An applier returns false both for properties it does not own and
		// for values it rejects. If the standing winner is claimed by some
		// applier, the property is owned and this value was rejected.
		var owned ResolvedStyle

		return !applyToScratch(&owned, prop, winner)
	}

	if !styleInternEqual(&blank, &blankWith) {
		return true
	}

	var base, over ResolvedStyle

	applyToScratch(&base, prop, winner)
	applyToScratch(&over, prop, winner)
	applyToScratch(&over, prop, value)

	return !styleInternEqual(&base, &over)
}
