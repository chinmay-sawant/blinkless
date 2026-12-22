package prepare

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/load"
	"github.com/chinmay-sawant/blinkless/internal/settings"
)

// networkResources builds a context whose loader uses policy and body cap.
func networkResources(t *testing.T, base string, policy load.NetworkPolicy, maxBody int64) ResourceContext {
	t.Helper()

	loader, err := load.NewLoaderWithNetworkPolicy(settings.LoadGlobal{}, policy)
	if err != nil {
		t.Fatalf("new loader: %v", err)
	}

	if maxBody > 0 {
		loader.MaxBodySize = maxBody
	}

	return NewResourceContext(loader, base+"/root.html", settings.DefaultLoadPage())
}

// Network WOFF2 loads, TrueType and CFF flavored alike, and stays under the
// same network policy, size limit and parser checks as every other fetch.
func TestFetchFontFaceNetworkWOFF2(t *testing.T) {
	t.Parallel()

	ttf := realWOFF2(t)

	cff, err := os.ReadFile(filepath.Join("..", "..", "fonts", "testdata", "fixture-cff.woff2"))
	if err != nil {
		t.Fatal(err)
	}

	bodies := map[string][]byte{
		"/ttf.woff2":       ttf,
		"/cff.woff2":       cff,
		"/truncated.woff2": cff[:len(cff)/2],
		"/header.woff2":    append([]byte("wOF2"), make([]byte, 44)...),
		"/short.woff2":     []byte("wOF2"),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bodies[r.URL.Path])
	}))
	t.Cleanup(server.Close)

	open := load.CompatibleNetworkPolicy()
	otherHost := load.CompatibleNetworkPolicy()
	otherHost.AllowedHosts = []string{"fonts.invalid"}

	cases := []struct {
		name, path string
		policy     load.NetworkPolicy
		maxBody    int64
		loads      bool
	}{
		{"truetype", "/ttf.woff2", open, 0, true},
		{"cff", "/cff.woff2", open, 0, true},
		{"private network blocked", "/ttf.woff2", load.RestrictedNetworkPolicy(), 0, false},
		{"host not allowed", "/ttf.woff2", otherHost, 0, false},
		{"over the body limit", "/ttf.woff2", open, int64(len(ttf)) - 1, false},
		{"truncated", "/truncated.woff2", open, 0, false},
		{"zero header", "/header.woff2", open, 0, false},
		{"signature only", "/short.woff2", open, 0, false},
	}

	for _, tc := range cases {
		var log bytes.Buffer

		resources := networkResources(t, server.URL, tc.policy, tc.maxBody)

		_, ok := fetchFontFace(t.Context(), resources, server.URL+tc.path, 1, &log, newBudget())
		if ok != tc.loads {
			t.Errorf("%s: ok = %v, log = %q", tc.name, ok, log.String())
		}
	}

	// The reconstructed bytes are charged to the document budget.
	budget := 1024
	if _, ok := fetchFontFace(t.Context(), networkResources(t, server.URL, open, 0),
		server.URL+"/cff.woff2", 1, io.Discard, &budget); ok {
		t.Error("face must be refused once the document budget is short")
	}

	// data: rules are unchanged.
	var log bytes.Buffer

	if _, ok := fetchFontFace(t.Context(), testResources(t), dataURL("font/ttf", readFontAsset(t)),
		1, &log, newBudget()); ok || !strings.Contains(log.String(), "must be WOFF2") {
		t.Errorf("data: TTF: ok = %v, log = %q", ok, log.String())
	}
}
