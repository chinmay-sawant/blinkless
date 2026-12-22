package fonts

import (
	"os"
	"path/filepath"
	"testing"
)

// --font-path accepts WOFF2 files, both outline flavors, and skips broken ones.
func TestScanFontDirsWOFF2(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := map[string][]byte{
		"face.woff2":   readFixture(t, "fixture.woff2"),
		"cff.WOFF2":    readFixture(t, "fixture-cff.woff2"),
		"broken.woff2": []byte("wOF2 not a font"),
	}

	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	reg := ScanFontDirs([]string{dir})

	for _, family := range []string{"Blinkless Fixture", "Blinkless CFF"} {
		if reg.Lookup([]string{family}, 400, false) == nil {
			t.Errorf("family %q not registered from WOFF2", family)
		}
	}

	// A single file path works too.
	one := ScanFontDirs([]string{filepath.Join(dir, "cff.WOFF2")})
	if one.Lookup([]string{"Blinkless CFF"}, 400, false) == nil {
		t.Error("single WOFF2 file path not registered")
	}
}
