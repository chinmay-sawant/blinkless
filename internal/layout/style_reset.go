package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	allProperty      = "all"
	resetInitial     = "initial"
	resetUnset       = "unset"
	resetInherit     = "inherit"
	resetRevert      = "revert"
	resetRevertLayer = "revert-layer"
	cascadeUAOrder   = -1
)

func resetValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case resetInitial:
		return resetInitial
	case resetUnset:
		return resetUnset
	case resetInherit:
		return resetInherit
	case resetRevert:
		return resetRevert
	case resetRevertLayer:
		return resetRevertLayer
	default:
		return ""
	}
}

func (candidate cascadeWin) beats(current cascadeWin) bool {
	return cascadeCandidateBeats(
		current,
		candidate.ids, candidate.classes, candidate.types,
		candidate.order, candidate.layer, candidate.important,
	)
}

func resetsProperty(prop string) bool {
	return prop != propDirection && prop != propUnicodeBidi && prop != "display" && !strings.HasPrefix(prop, "--")
}

// applyReset handles the CSS `all` shorthand (initial, unset, inherit, revert,
// revert-layer). Deletes weaker winners for resettable properties while
// preserving UA winners on revert/revert-layer and other-layer winners on
// revert-layer.
func applyReset(wins map[string]cascadeWin, reset cascadeWin) {
	reset.value = resetValue(reset.value)
	if reset.value == "" {
		return
	}

	if previous, ok := wins[allProperty]; ok && !reset.beats(previous) {
		return
	}

	keepUA := reset.value == resetRevert || reset.value == resetRevertLayer

	for name, current := range wins {
		if name == allProperty || !resetsProperty(name) || !reset.beats(current) {
			continue
		}

		if keepUA && current.order == cascadeUAOrder {
			continue
		}

		if reset.value == resetRevertLayer && current.layer != reset.layer {
			continue
		}

		delete(wins, name)
	}

	wins[allProperty] = reset
}

// applyAllInherit starts sty from the parent's used style for all:inherit,
// preserving unicode-bidi (excluded from `all` per CSS Cascade) and resetting
// CustomProps so custom property merging runs cleanly afterward.
func applyAllInherit(sty, parent *ResolvedStyle) {
	if sty == nil || parent == nil {
		return
	}

	groups := sty.groups
	unicodeBidi := sty.inlineText().UnicodeBidi
	*sty = *parent
	sty.groups = groups
	sty.CustomProps = nil
	if sty.inlineText().UnicodeBidi != unicodeBidi {
		sty.editInlineText().UnicodeBidi = unicodeBidi
	}
}

// layerLosers retains the best cascaded declaration per (property, layer) for
// one element. Allocated only when the element's matched rules contain
// `all: revert-layer`.
type layerLosers map[string]map[int]cascadeWin

func recordLoser(losers layerLosers, prop string, candidate cascadeWin) {
	if losers == nil || prop == allProperty {
		return
	}

	byLayer := losers[prop]
	if byLayer == nil {
		byLayer = make(map[int]cascadeWin)
		losers[prop] = byLayer
	}

	if current, ok := byLayer[candidate.layer]; !ok || candidate.beats(current) {
		byLayer[candidate.layer] = candidate
	}
}

func cascadeHasRevertLayer(decls []css.Declaration) bool {
	for _, d := range decls {
		if d.Prop == allProperty && resetValue(d.Value) == resetRevertLayer {
			return true
		}
	}

	return false
}

func cascadeHitsHaveRevertLayer(hits []ruleHit) bool {
	for _, hit := range hits {
		if cascadeHasRevertLayer(hit.rule.Decls) {
			return true
		}
	}

	return false
}

// applyRevertLayerRollback restores the best retained lower-layer loser for
// every resettable property deleted by an `all: revert-layer` winner.
func applyRevertLayerRollback(wins map[string]cascadeWin, losers layerLosers) {
	if losers == nil {
		return
	}

	reset, ok := wins[allProperty]
	if !ok || reset.value != resetRevertLayer {
		return
	}

	for prop, byLayer := range losers {
		if !resetsProperty(prop) {
			continue
		}

		if _, present := wins[prop]; present {
			continue
		}

		if best, found := bestLoserBelowReset(byLayer, reset); found {
			wins[prop] = best
		}
	}
}

func bestLoserBelowReset(byLayer map[int]cascadeWin, reset cascadeWin) (cascadeWin, bool) {
	var best cascadeWin
	found := false

	for layer, win := range byLayer {
		if layer == reset.layer || !layerBeats(reset.layer, layer) || win.beats(reset) {
			continue
		}

		if !found || layerBeats(layer, best.layer) {
			best, found = win, true
		}
	}

	return best, found
}
