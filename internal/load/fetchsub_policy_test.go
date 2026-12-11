package load_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFetchSubNetworkBaseRefusesLocalFiles checks that a document fetched over
// http or https cannot pull in a local file through a file: reference.
func TestFetchSubNetworkBaseRefusesLocalFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.css")

	if err := os.WriteFile(secret, []byte("a{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	loader := mustLoader(t)
	loader.EnableLocalFileAccess = true
	loader.Allow = []string{dir}

	for _, base := range []string{
		"https://example.com/page.html",
		"http://example.com/a/",
		" https://example.com/page.html",
	} {
		for _, ref := range []string{"file://" + secret, "file:///etc/hostname", "FILE://" + secret} {
			_, err := loader.FetchSub(t.Context(), base, ref, defaultLP())
			if err == nil || !strings.Contains(err.Error(), "blocked file access") {
				t.Fatalf("FetchSub(%q, %q) error = %v, want blocked file access", base, ref, err)
			}
		}
	}

	// A local base may still load a local file the ACL allows.
	res, err := loader.FetchSub(t.Context(), "file://"+dir+"/index.html", "secret.css", defaultLP())
	if err != nil || string(res.Body) != "a{}" {
		t.Fatalf("local base FetchSub = %v, %v, want the file body", res, err)
	}
}
