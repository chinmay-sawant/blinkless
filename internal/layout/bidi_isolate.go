package layout

import (
	"math"
	"slices"
)

// An isolate (unicode-bidi: isolate, isolate-override or plaintext, so also
// <bdo>) counts as one neutral character for the text around it (UAX #9 rule
// X5a to X6a). Its items keep the order they have among themselves.

const isolatePlaceholder = "\ufffc"

// markIsolate tags the items of one isolating scope. An outer scope runs after
// the ones inside it, so the outermost tag wins.
// The id is the scope's position in the run, which siblings cannot share.
func markIsolate(mode string, items []inlineItem, start int) {
	switch mode {
	case unicodeBidiIsolate, unicodeBidiIsolateOverride, unicodeBidiPlaintext:
	default:
		return
	}

	for i := start; i < len(items); i++ {
		items[i].isolate = int32(start%math.MaxInt32) + 1
	}
}

func hasIsolate(line []inlineItem) bool {
	return slices.ContainsFunc(line, func(item inlineItem) bool { return item.isolate != 0 })
}

// foldIsolates replaces each isolate's units with one placeholder unit.
func foldIsolates(units []bidiUnit) []bidiUnit {
	out := make([]bidiUnit, 0, len(units))

	for start := 0; start < len(units); {
		id := units[start].item.isolate
		end := start + 1

		if id == 0 {
			out = append(out, units[start])
			start = end

			continue
		}

		for end < len(units) && units[end].item.isolate == id {
			end++
		}

		out = append(out, bidiUnit{item: inlineItem{text: isolatePlaceholder}, group: units[start:end]})
		start = end
	}

	return out
}

// unfoldIsolates puts each isolate's units back where its placeholder landed. A
// right-to-left override reverses them; anything else is already in order.
func unfoldIsolates(units []bidiUnit) []bidiUnit {
	out := make([]bidiUnit, 0, len(units))

	for _, unit := range units {
		if unit.group == nil {
			out = append(out, unit)

			continue
		}

		group := slices.Clone(unit.group)

		if group[0].item.bidiForced {
			for i := range group {
				group[i].level = 1
			}

			slices.Reverse(group)
		}

		out = append(out, group...)
	}

	return out
}
