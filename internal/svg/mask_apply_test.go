package svg

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"testing"
)

func maskDemo(maskType string) []byte {
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="140" height="38" viewBox="0 0 140 38">`+
		`<defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" x2="140"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#333333"/></linearGradient>`+
		`<mask id="k" style="mask-type:%s;"><rect width="140" height="38" fill="url(#g)"/></mask></defs>`+
		`<rect width="140" height="38" fill="#1f4b99" mask="url(#k)"/></svg>`, maskType))
}

// alpha8 folds one 16-bit RGBA channel to 8 bits. RGBA channels top at
// 0xffff, so the shift already fits uint8; the clamp keeps the conversion
// provably in range for any caller value.
func alpha8(a uint32) uint8 {
	hi := a >> 8
	if hi > 0xff {
		return 0xff
	}

	return uint8(hi)
}

func maskAlphaAt(t *testing.T, data []byte, x int) uint8 {
	t.Helper()

	out, w, _, err := RasterizeContext(context.Background(), data, 140)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}

	bd := img.Bounds()
	_, _, _, a := img.At(bd.Min.X+x*bd.Dx()/w, bd.Min.Y+bd.Dy()/2).RGBA()

	return alpha8(a)
}

func TestSVGMaskTypeAlphaVersusLuminance(t *testing.T) {
	t.Parallel()

	alphaRight := maskAlphaAt(t, maskDemo("alpha"), 130)
	lumRight := maskAlphaAt(t, maskDemo("luminance"), 130)
	lumLeft := maskAlphaAt(t, maskDemo("luminance"), 5)

	if alphaRight < 250 {
		t.Fatalf("alpha mask keeps the rect solid, got alpha %d", alphaRight)
	}

	if lumRight > 90 || lumRight < 30 {
		t.Fatalf("luminance mask fades to about 0.2 at the right, got alpha %d", lumRight)
	}

	if lumLeft < 235 {
		t.Fatalf("luminance mask is near solid at the left, got alpha %d", lumLeft)
	}
}

func TestSVGMaskHidesWhereMaskIsBlack(t *testing.T) {
	t.Parallel()

	doc := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="20" viewBox="0 0 100 20">` +
		`<mask id="m"><rect width="50" height="20" fill="#fff"/><rect x="50" width="50" height="20" fill="#000"/></mask>` +
		`<rect width="100" height="20" fill="#f00" style="mask:url(#m)"/></svg>`)

	if a := maskAlphaAt(t, doc, 20); a < 250 {
		t.Fatalf("white half of the mask shows the rect, got alpha %d", a)
	}

	if a := maskAlphaAt(t, doc, 80); a > 5 {
		t.Fatalf("black half of the mask hides the rect, got alpha %d", a)
	}
}

func TestSVGMaskWithScaledViewBoxAndObjectBBoxGradient(t *testing.T) {
	t.Parallel()

	doc := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="38" viewBox="0 0 140 38">` +
		`<defs><linearGradient id="g" x1="0" x2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#333333"/></linearGradient>` +
		`<mask id="k" style="mask-type:luminance;"><rect width="140" height="38" fill="url(#g)"/></mask></defs>` +
		`<rect width="140" height="38" fill="#1f4b99" mask="url(#k)"/></svg>`)

	left := maskAlphaAt(t, doc, 5)
	right := maskAlphaAt(t, doc, 130)

	if left < 230 {
		t.Fatalf("expected left side near opaque, got alpha %d", left)
	}

	if right > 90 || right < 30 {
		t.Fatalf("expected right side faded by luminance gradient, got alpha %d", right)
	}
}
