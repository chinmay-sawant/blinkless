package layout

import (
	"bytes"
	"image"
	"image/color"
	_ "image/png"
	"testing"
)

func TestBorderImageSlicePercentSymmetry(t *testing.T) {
	t.Parallel()

	render := func(slice string) []Op {
		doc := `<!DOCTYPE html><html><body style="margin:0">` +
			`<div style="width:120px;height:36px;border:6px solid #1f4b99;box-sizing:border-box;` +
			`border-image-source:linear-gradient(90deg, #1f4b99 0 10%, #e4572e 10% 33%, #1f4b99 33% 67%, #f2b705 67% 100%);` +
			`border-image-slice:` + slice + `;"></div>` +
			`</body></html>`
		return opsOfKind(layoutHTML(t, doc), OpImage)
	}

	decode := func(op Op) image.Image {
		t.Helper()
		img, _, err := image.Decode(bytes.NewReader(op.Image))
		if err != nil {
			t.Fatalf("decode border-image slice: %v", err)
		}
		return img
	}

	rgbAt := func(img image.Image, fracX float64) color.NRGBA {
		b := img.Bounds()
		x := b.Min.X + int(fracX*float64(b.Dx()-1))
		y := b.Min.Y + b.Dy()/2
		return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	}

	wantOrange := color.NRGBA{R: 0xe4, G: 0x57, B: 0x2e, A: 0xff}
	wantBlue := color.NRGBA{R: 0x1f, G: 0x4b, B: 0x99, A: 0xff}
	wantYellow := color.NRGBA{R: 0xf2, G: 0xb7, B: 0x05, A: 0xff}

	// 10% slice: top (op[1]) and bottom (op[6]) edges must be identical and
	// carry orange (left), blue (middle), and yellow (right).
	imgs10 := render("10%")
	if len(imgs10) != 8 {
		t.Fatalf("slice 10%%: got %d image ops, want 8", len(imgs10))
	}
	top10 := decode(imgs10[1])
	bot10 := decode(imgs10[6])
	if top10.Bounds() != bot10.Bounds() {
		t.Fatalf("slice 10%%: top bounds %v != bottom bounds %v", top10.Bounds(), bot10.Bounds())
	}
	for _, tc := range []struct {
		frac float64
		want color.NRGBA
	}{
		{0.05, wantOrange},
		{0.50, wantBlue},
		{0.95, wantYellow},
	} {
		if got := rgbAt(top10, tc.frac); got != tc.want {
			t.Errorf("slice 10%% top@%.2f = %v, want %v", tc.frac, got, tc.want)
		}
		if got := rgbAt(bot10, tc.frac); got != tc.want {
			t.Errorf("slice 10%% bottom@%.2f = %v, want %v", tc.frac, got, tc.want)
		}
	}

	// 33% slice: top (op[1]) and bottom (op[6]) edges take only the middle blue band (33%..67%).
	imgs33 := render("33%")
	if len(imgs33) != 8 {
		t.Fatalf("slice 33%%: got %d image ops, want 8", len(imgs33))
	}
	top33 := decode(imgs33[1])
	bot33 := decode(imgs33[6])
	for _, frac := range []float64{0.1, 0.5, 0.9} {
		if got := rgbAt(top33, frac); got != wantBlue {
			t.Errorf("slice 33%% top@%.2f = %v, want blue %v", frac, got, wantBlue)
		}
		if got := rgbAt(bot33, frac); got != wantBlue {
			t.Errorf("slice 33%% bottom@%.2f = %v, want blue %v", frac, got, wantBlue)
		}
	}
}
