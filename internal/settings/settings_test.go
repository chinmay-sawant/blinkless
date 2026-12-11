package settings

import "testing"

func TestDefaultPdfGlobalSnapshot(t *testing.T) {
	t.Parallel()

	global := DefaultPdfGlobal()
	if len(global.FontPaths) != 0 || global.UseSystemFonts {
		t.Errorf("default global = %+v, want no font paths and no system fonts", global)
	}
}

func TestDefaultLoadPageSnapshot(t *testing.T) {
	t.Parallel()

	load := DefaultLoadPage()
	if !load.BlockLocalFileAccess {
		t.Error("default blockLocalFileAccess must be true")
	}

	if load.LoadErrorHandling != LoadErrorAbort {
		t.Error("default loadErrorHandling must be abort")
	}
}

func TestEnumStringReportsUnknownForInvalid(t *testing.T) {
	t.Parallel()

	if got := LoadErrorHandling(42).String(); got != sUnknown {
		t.Errorf("LoadErrorHandling(42).String() = %q, want unknown", got)
	}

	if got := MediaType(7).String(); got != sUnknown {
		t.Errorf("MediaType(7).String() = %q, want unknown", got)
	}
}

func TestMediaTypeZeroIsUnset(t *testing.T) {
	t.Parallel()

	if MediaType(0) != MediaUnset {
		t.Fatalf("MediaType zero value = %d, want MediaUnset", MediaType(0))
	}
}

func TestHttpErrorCode(t *testing.T) {
	t.Parallel()

	if HttpErrorCode(401) != 3 {
		t.Error("401 must map to exit 3")
	}

	if HttpErrorCode(500) != 1 {
		t.Error("500 must map to exit 1")
	}
}
