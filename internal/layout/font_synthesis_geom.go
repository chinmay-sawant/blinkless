package layout

import (
	"strings"
	"unicode"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

const (
	synthSmallCapsScale      = 0.8
	synthSubSuperScale       = 0.65
	synthSubShiftRatio       = 0.2
	synthSuperShiftRatio     = 0.35
	synthObliqueSkew         = 0.22
	fontWidthReference       = 100
	fontVariantCapsSmall     = "small-caps"
	fontVariantCapsAllSmall  = "all-small-caps"
	fontVariantCapsPetite    = "petite-caps"
	fontVariantCapsAllPetite = "all-petite-caps"
)

func fontWidthScale(sty *ResolvedStyle) float64 {
	if sty == nil || sty.font().FontWidth <= 0 || sty.font().FontWidth == 100 {
		return 1
	}

	return sty.font().FontWidth / fontWidthReference
}

// smallCapsTextRun is one contiguous synthetic small-caps segment. Original
// capitals keep scale 1 so only lowercase letters shrink; all-small-caps and
// all-petite-caps also shrink original capitals.
type smallCapsTextRun struct {
	text  string
	scale float64
}

func syntheticSmallCapsMode(sty *ResolvedStyle) (string, bool) {
	if sty == nil || !sty.font().FontSynthesisSmallCaps {
		return "", false
	}

	switch sty.font().FontVariantCaps {
	case fontVariantCapsSmall, fontVariantCapsAllSmall, fontVariantCapsPetite, fontVariantCapsAllPetite:
		return sty.font().FontVariantCaps, true
	default:
		return "", false
	}
}

// synthesizeSmallCapsRune maps one rune under synthetic small-caps. Original
// capitals, digits, punctuation, and whitespace stay at full size for
// small-caps and petite-caps; all-small-caps and all-petite-caps uppercase
// and scale every letter.
func synthesizeSmallCapsRune(sty *ResolvedStyle, r rune) (rune, float64, bool) {
	mode, active := syntheticSmallCapsMode(sty)
	if !active {
		return r, 1, false
	}

	switch mode {
	case fontVariantCapsSmall, fontVariantCapsPetite:
		if unicode.IsLower(r) {
			return unicode.ToUpper(r), synthSmallCapsScale, true
		}

		return r, 1, true
	default:
		if unicode.IsLetter(r) {
			return unicode.ToUpper(r), synthSmallCapsScale, true
		}

		return r, 1, true
	}
}

// synthesizeSmallCapsRuns splits text into same-scale segments so a mixed
// case run keeps true capitals at full height while lowercase letters become
// smaller capitals. active is false when no synthetic small-caps change is
// needed, including font-synthesis-small-caps: none.
func synthesizeSmallCapsRuns(sty *ResolvedStyle, text string) ([]smallCapsTextRun, bool) {
	if text == "" {
		return nil, false
	}

	if _, active := syntheticSmallCapsMode(sty); !active {
		return nil, false // no runs: this is on every text measure
	}

	var (
		runs     []smallCapsTextRun
		builder  strings.Builder
		curScale = -1.0
		changed  bool
	)

	flush := func() {
		if builder.Len() == 0 {
			return
		}

		runs = append(runs, smallCapsTextRun{text: builder.String(), scale: curScale})
		builder.Reset()
	}

	for _, r := range text {
		out, scale, _ := synthesizeSmallCapsRune(sty, r)
		if out != r || scale != 1 {
			changed = true
		}

		if curScale >= 0 && scale != curScale {
			flush()
		}

		curScale = scale
		builder.WriteRune(out)
	}

	flush()

	if !changed {
		return []smallCapsTextRun{{text: text, scale: 1}}, false
	}

	return runs, true
}

func synthesizePositionAdjust(sty *ResolvedStyle, size float64) (float64, float64) {
	if sty == nil || !sty.font().FontSynthesisPosition {
		return 1, 0
	}

	switch sty.font().FontVariantPosition {
	case verticalAlignSub:
		return synthSubSuperScale, size * synthSubShiftRatio
	case verticalAlignSuper:
		return synthSubSuperScale, -size * synthSuperShiftRatio
	default:
		return 1, 0
	}
}

func needsFakeOblique(sty *ResolvedStyle, face *pdf.Font) bool {
	if sty == nil || !sty.FontItalic || !sty.font().FontSynthesisStyle {
		return false
	}

	if face == nil {
		return true
	}

	return !face.Italic()
}
