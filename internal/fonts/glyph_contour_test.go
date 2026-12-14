package fonts

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/fonts/assets"
)

func TestGlyphRightProfileStemNarrowerThanCrossbar(t *testing.T) {
	t.Parallel()

	fnt, err := ParseTTF(assets.LiberationSansBold())
	if err != nil {
		t.Fatalf("ParseTTF: %v", err)
	}

	const (
		sizePt     = 36.0
		numRows    = 36
		baselinePt = 30.0
		totalHPt   = 36.0
	)

	profile, hit := fnt.GlyphRightProfile('T', sizePt, numRows, baselinePt, totalHPt)
	if len(profile) != numRows || len(hit) != numRows {
		t.Fatalf("unexpected profile lengths: %d, %d", len(profile), len(hit))
	}

	// Find max right edge in the upper third (crossbar of 'T') vs lower half (stem).
	var upperMax, lowerMax float64
	var upperHit, lowerHit bool

	for i := range numRows {
		if !hit[i] {
			continue
		}

		if i < numRows/3 {
			if !upperHit || profile[i] > upperMax {
				upperMax = profile[i]
				upperHit = true
			}
		} else if i >= numRows/2 && i < numRows*5/6 {
			if !lowerHit || profile[i] > lowerMax {
				lowerMax = profile[i]
				lowerHit = true
			}
		}
	}

	if !upperHit || !lowerHit {
		t.Fatalf("expected hits in both crossbar and stem: upperHit=%v lowerHit=%v", upperHit, lowerHit)
	}

	if lowerMax >= upperMax-4 {
		t.Errorf("T stem right edge %.2fpt should be clearly narrower than crossbar %.2fpt",
			lowerMax, upperMax)
	}
}
