package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// backgroundLonghandValueAccepted is the grammar gate for the background
// longhands that hold free text in the style (position, size, repeat,
// attachment, clip, origin, blend mode). Their appliers store whatever they
// are given, so without this gate a malformed later declaration would replace
// a valid earlier one, which CSS says it must not.
func backgroundLonghandValueAccepted(prop, value string) (accepted, handled bool) {
	val := strings.ToLower(strings.TrimSpace(value))

	switch prop {
	case "background-clip", "background-origin":
		return backgroundBoxValueAccepted(prop, val), true
	case "background-size":
		return backgroundSizeValueAccepted(val), true
	case "background-blend-mode":
		for _, layer := range strings.Split(val, ",") {
			if _, ok := normalizeBlendMode(strings.TrimSpace(layer)); !ok {
				return false, true
			}
		}

		return val != "", true
	case "background-attachment":
		for _, layer := range strings.Split(val, ",") {
			switch strings.TrimSpace(layer) {
			case "scroll", "local", backgroundAttachFixed:
			default:
				return false, true
			}
		}

		return true, true
	case "background-position", "background-position-x", "background-position-y":
		return backgroundPositionValueAccepted(val), true
	case "background-position-block", "background-position-inline":
		return backgroundPositionValueAccepted(strings.NewReplacer("start", "left", "end", "right").Replace(val)), true
	case "background-repeat", "background-repeat-x", "background-repeat-y",
		"background-repeat-block", "background-repeat-inline":
		for layer := range strings.SplitSeq(val, ",") {
			if !backgroundRepeatValueAccepted(prop, layer) {
				return false, true
			}
		}

		return true, true
	default:
		return false, false
	}
}

func backgroundBoxValueAccepted(prop, val string) bool {
	switch val {
	case "content-box", "border-box", "padding-box":
		return true
	case "text":
		return prop == "background-clip"
	default:
		return false
	}
}

func backgroundSizeValueAccepted(val string) bool {
	if val == "" {
		return false
	}

	for layer := range strings.SplitSeq(val, ",") {
		if !backgroundSizeLayerAccepted(strings.TrimSpace(layer)) {
			return false
		}
	}

	return true
}

func backgroundSizeLayerAccepted(layer string) bool {
	if layer == "cover" || layer == "contain" {
		return true
	}

	parts := strings.Fields(layer)
	if len(parts) == 0 || len(parts) > 2 {
		return false
	}

	for _, part := range parts {
		if part == "auto" {
			continue
		}

		if strings.HasSuffix(part, "%") {
			if _, _, ok := css.ParseLength(part); !ok {
				return false
			}

			continue
		}

		length, _, ok := css.ParseLength(part)
		if !ok || length < 0 {
			return false
		}
	}

	return true
}

func backgroundPositionValueAccepted(val string) bool {
	for layer := range strings.SplitSeq(val, ",") {
		tokens := strings.Fields(layer)
		if len(tokens) == 0 || len(tokens) > 4 {
			return false
		}

		for _, tok := range tokens {
			switch tok {
			case "left", "right", "center", "top", "bottom":
				continue
			}

			if _, _, ok := css.ParseLength(tok); !ok {
				return false
			}
		}
	}

	return true
}

func backgroundRepeatValueAccepted(prop, val string) bool {
	tokens := strings.Fields(val)
	maxTokens := 2

	if prop != "background-repeat" {
		maxTokens = 1
	}

	if len(tokens) == 0 || len(tokens) > maxTokens {
		return false
	}

	for _, tok := range tokens {
		switch tok {
		case backgroundRepeatRepeat, backgroundRepeatNoRepeat, "space", borderRepeatRound:
		case "repeat-x", "repeat-y":
			if prop != "background-repeat" || len(tokens) != 1 {
				return false
			}
		default:
			return false
		}
	}

	return true
}
