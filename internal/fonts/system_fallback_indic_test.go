package fonts

import "testing"

// Indic runes must be served, and from Indic files only, so CJK files do not
// use up the load cap before an Indic face is reached.
func TestSystemFallbackIndicCandidates(t *testing.T) {
	if !systemFallbackRune('प') || classOf('த') != classIndic || classOf('日') != classCJK ||
		!systemFallbackRune('🗻') || classOf('🗻') != classEmoji {
		t.Fatal("Indic rune classification is wrong")
	}

	plat := hostFontPlatform()
	plat.goos = "windows"
	plat.exists = func(string) bool { return true }

	var indic int
	for _, c := range systemFontCandidates(plat) {
		if c.class == classIndic {
			indic++
		}
	}

	if want := len(windowsIndicRegularFonts) + len(windowsIndicBoldFonts); indic != want {
		t.Fatalf("indic candidates = %d, want %d", indic, want)
	}
}
