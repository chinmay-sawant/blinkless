package layout

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// layoutSVGFile lays out body with every image being an SVG file with the given
// root attributes. In a viewBox of 512 by 512 its left half is green and its
// right half blue.
func layoutSVGFile(t *testing.T, attrs, decls, body string) *Result {
	t.Helper()

	doc := `<svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `>` +
		`<rect width="256" height="512" fill="#00ff00"/><rect x="256" width="256" height="512" fill="#0000ff"/></svg>`

	res, err := Layout(mustParse(t, `<html><body>`+body+`</body></html>`), Options{
		Width: testViewport, Height: 800, Background: true,
		Images: func(string) ([]byte, error) { return []byte(doc), nil },
		Sheets: []*css.Stylesheet{sheet(t, `html, body { margin: 0; } `+decls)},
	})
	if err != nil {
		t.Fatal(err)
	}

	return res
}

// TestSVGFileIntrinsicSize checks the size of an <img> whose page gives none.
func TestSVGFileIntrinsicSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		attrs        string
		wantW, wantH float64 // CSS pixels
	}{
		{`width="32" height="32" viewBox="0 0 512 512"`, 32, 32},
		{`width="32px" height="16px" viewBox="0 0 512 512"`, 32, 16},
		{`width="300" height="300" viewBox="0 0 10 10"`, 300, 300},
		{`width="32" viewBox="0 0 512 256"`, 32, 16},
		{`height="32" viewBox="0 0 512 256"`, 64, 32},
		{`width="1in" height="25.4mm" viewBox="0 0 512 512"`, 96, 96},
		{`width="30pt" height="30pt" viewBox="0 0 512 512"`, 40, 40},
		{`width="100%" height="100%" viewBox="0 0 200 100"`, 200, 100},
		{`viewBox="0 0 24 24"`, 24, 24},
		{`width="32" height="20"`, 32, 20},
	}

	for _, tc := range tests {
		t.Run(tc.attrs, func(t *testing.T) {
			t.Parallel()

			images := opsOfKind(layoutSVGFile(t, tc.attrs, ``, `<img src="p.svg">`), OpImage)
			if len(images) != 1 {
				t.Fatalf("%d images, want 1", len(images))
			}

			if !near(images[0].W, pxToPt(tc.wantW)) || !near(images[0].H, pxToPt(tc.wantH)) {
				t.Errorf("%.2f x %.2f px, want %v x %v", images[0].W/pxToPt(1), images[0].H/pxToPt(1), tc.wantW, tc.wantH)
			}
		})
	}
}

// TestSVGFileRasterDensity: neither the viewBox nor the size alone sets how
// densely the file is drawn, so it is sharp at its size and when enlarged.
func TestSVGFileRasterDensity(t *testing.T) {
	t.Parallel()

	for attrs, least := range map[string]int{
		`width="32" height="32" viewBox="0 0 512 512"`: 512,
		`width="300" height="300" viewBox="0 0 10 10"`: 300,
	} {
		images := opsOfKind(layoutSVGFile(t, attrs, ``, `<img src="p.svg">`), OpImage)

		data, _, _ := images[0].ImageBytes()

		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		if cfg.Width < least || cfg.Height < least {
			t.Errorf("%s: raster of %d x %d, want %d at least", attrs, cfg.Width, cfg.Height, least)
		}
	}
}

// TestSVGFileBackgroundSize: a background without a size takes the same one.
func TestSVGFileBackgroundSize(t *testing.T) {
	t.Parallel()

	images := opsOfKind(layoutSVGFile(t, `width="32" height="32" viewBox="0 0 512 512"`,
		`div { height: 100pt; background: url(p.svg) no-repeat; }`, `<div></div>`), OpImage)
	if len(images) != 1 || !near(images[0].W, pxToPt(32)) || !near(images[0].H, pxToPt(32)) {
		t.Errorf("background painted as %+v, want one image of 32 px", images)
	}
}

// TestSVGFileCropKeepsBothHalves: cropping reads the pixels of the raster, not
// the size of the image.
func TestSVGFileCropKeepsBothHalves(t *testing.T) {
	t.Parallel()

	for name, decls := range map[string]string{
		"object-fit":      `img { width: 60pt; height: 90pt; object-fit: cover; }`,
		"object-view-box": `img { width: 60pt; height: 90pt; object-view-box: inset(0 25% 0 25%); }`,
	} {
		images := opsOfKind(layoutSVGFile(t, `width="32" height="32" viewBox="0 0 512 512"`, decls,
			`<img src="p.svg">`), OpImage)
		if len(images) != 1 {
			t.Fatalf("%s: %d images, want 1", name, len(images))
		}

		data, _, _ := images[0].ImageBytes()

		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		mid := img.Bounds().Dy() / 2
		_, green, _, _ := img.At(img.Bounds().Min.X+1, mid).RGBA()
		_, _, blue, _ := img.At(img.Bounds().Max.X-2, mid).RGBA()

		if green < 0xf000 || blue < 0xf000 {
			t.Errorf("%s: left %v, right %v", name, img.At(img.Bounds().Min.X+1, mid), img.At(img.Bounds().Max.X-2, mid))
		}
	}
}
