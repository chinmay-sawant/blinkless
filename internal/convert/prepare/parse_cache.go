package prepare

import (
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// Inline <style> text rarely changes between two builds of the same page, but
// every build used to parse it again into fresh *css.Stylesheet objects. Fresh
// objects defeat everything downstream that keys on sheet identity: the
// compiled selector index, the cross-layout style and match caches. The parse
// cache returns one shared sheet for identical text.
//
// A parsed sheet is read-only by contract (the rule index and every ruleHit
// hold pointers into it), so sharing it is safe. The cache is bounded by entry
// count and by total source bytes; a sheet that does not fit is parsed and
// returned without being stored.
const (
	maxParsedInlineSheets = 64
	maxParsedInlineBytes  = 16 << 20
)

var parsedInline = struct {
	mu    sync.Mutex
	bySrc map[string]*css.Stylesheet
	bytes int
}{bySrc: make(map[string]*css.Stylesheet)}

// parseInlineSheet parses src, reusing the sheet an earlier call parsed from
// identical text. A parse error is returned every time and never cached.
func parseInlineSheet(src string) (*css.Stylesheet, error) {
	parsedInline.mu.Lock()
	sheet := parsedInline.bySrc[src]
	parsedInline.mu.Unlock()

	if sheet != nil {
		return sheet, nil
	}

	sheet, err := css.Parse(src)
	if err != nil {
		return nil, err //nolint:wrapcheck // same error the direct parse returned
	}

	parsedInline.mu.Lock()
	defer parsedInline.mu.Unlock()

	if existing := parsedInline.bySrc[src]; existing != nil {
		return existing, nil
	}

	if len(src) > maxParsedInlineBytes {
		return sheet, nil
	}

	for len(parsedInline.bySrc) >= maxParsedInlineSheets || parsedInline.bytes+len(src) > maxParsedInlineBytes {
		for k := range parsedInline.bySrc {
			parsedInline.bytes -= len(k)
			delete(parsedInline.bySrc, k)

			break
		}
	}

	parsedInline.bySrc[src] = sheet
	parsedInline.bytes += len(src)

	return sheet, nil
}
