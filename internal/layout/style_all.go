package layout

// allSentinelInitial and allSentinelInherit are private cascade values.
// Appliers that see the keyword "initial" leave an inherited color in place,
// so the shorthand records a sentinel, blocks or allows inheritance, then
// drops the sentinel before those appliers run.
const (
	allSentinelInitial = "\x00all-initial"
	allSentinelInherit = "\x00all-inherit"
)

// Property names the all reset pass compares against.
const (
	propBackgroundColor = "background-color"
	propUnicodeBidi     = "unicode-bidi"
	propDirection       = "direction"
)

// applyAllProps consumes a leftover all declaration. The reset pass in
// style_reset.go handles initial, inherit, and unset. revert, revert-layer,
// revert-rule, and a bad token reach here and do not walk cascade origins.
func applyAllProps(
	_ *ResolvedStyle, prop, _ string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	return prop == "all"
}

// takeAllInheritSentinels removes inherit sentinels so inheritProps copies
// those properties. It reports whether background-color asked for the parent
// fill. background-color is not in the inherit table, so the caller copies
// that field itself.
func takeAllInheritSentinels(raw map[string]string) bool {
	bgInherit := false

	for prop, value := range raw {
		if value != allSentinelInherit {
			continue
		}

		if prop == propBackgroundColor {
			bgInherit = true
		}

		delete(raw, prop)
	}

	return bgInherit
}

// dropAllInitialSentinels removes initial sentinels after inheritProps has
// seen them. Leaving the key in place through that copy is what stops the
// parent color from sticking. Appliers must not parse the sentinel.
func dropAllInitialSentinels(raw map[string]string) {
	for prop, value := range raw {
		if value == allSentinelInitial {
			delete(raw, prop)
		}
	}
}
