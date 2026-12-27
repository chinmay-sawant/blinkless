package fonts

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// System CJK, Indic, and emoji fallback.
//
// The bundled faces (Liberation, DejaVu) carry no Han, kana, Hangul, Indic
// scripts, or most emoji. When
// layout meets such a character and no CSS family, bundled face, or opt-in
// registry face covers it, this file lends a face from the operating system's
// own font files instead of leaving a missing-glyph box.
//
// It is on by default and deliberately narrow:
//   - it only runs for CJK, fullwidth, Indic, symbol, and emoji code points (see
//     systemFallbackRune), and each group reads only its own candidate files,
//     so Latin documents never touch the file system;
//   - it reads a short per-OS candidate list, never a whole font directory
//     tree on Windows or macOS;
//   - each file is read and parsed once, on the first lookup that needs it;
//   - SetSystemFallback(false) or BLINKLESS_SYSTEM_FONTS=off turns it off.
//
// Collections (.ttc) are split into standalone faces so downstream shapers
// can load them one face at a time. CFF/OTTO faces are skipped like anywhere
// else in this package.

const (
	systemFontsEnvVar   = "BLINKLESS_SYSTEM_FONTS"
	systemFontsOffValue = "off"
	// systemFallbackCacheMax bounds the per-code-point result cache.
	systemFallbackCacheMax = 8192
	// linuxScanDepth is how many directory levels below a font root are read.
	linuxScanDepth = 3
	// systemFallbackScanMax bounds how many files the Linux scan keeps.
	systemFallbackScanMax = 64
	// systemFallbackMaxLoaded caps how many distinct system font files are
	// loaded and retained in memory. Four faces cover Japanese, Simplified
	// Chinese, Traditional Chinese, and Korean without pinning hundreds of
	// megabytes of redundant weights on a single missing rune.
	systemFallbackMaxLoaded = 4
)

// systemFallbackOff is the process-wide switch. It starts from the
// environment so an operator can opt out without a code change.
var systemFallbackOff atomic.Bool

func init() {
	if strings.EqualFold(os.Getenv(systemFontsEnvVar), systemFontsOffValue) {
		systemFallbackOff.Store(true)
	}
}

// SetSystemFallback turns the operating-system CJK fallback on or off for
// the whole process. It is on by default.
func SetSystemFallback(enabled bool) { systemFallbackOff.Store(!enabled) }

// SystemFallbackEnabled reports whether the fallback is on.
func SystemFallbackEnabled() bool { return !systemFallbackOff.Load() }

// fontClass groups code points with the candidate files that can serve them.
type fontClass uint8

const (
	classCJK fontClass = iota
	classIndic
	classEmoji
)

// indicRune reports whether r is in the Devanagari through Lao blocks, which
// covers the Indic scripts, Sinhala, and Thai.
func indicRune(r rune) bool { return r >= 0x0900 && r <= 0x0EFF }

// emojiRune reports whether r is a symbol, pictograph, or regional indicator.
func emojiRune(r rune) bool {
	return r >= 0x2300 && r <= 0x2BFF || r >= 0x1F000 && r <= 0x1FAFF
}

func classOf(r rune) fontClass {
	switch {
	case indicRune(r):
		return classIndic
	case emojiRune(r):
		return classEmoji
	default:
		return classCJK
	}
}

// systemFallbackRune reports whether r is a code point the system fallback
// serves: CJK ideographs and symbols, kana, Hangul, compatibility and
// fullwidth forms. Emoji and general symbols are not served here.
func systemFallbackRune(r rune) bool {
	switch {
	case indicRune(r), emojiRune(r):
		return true
	case r >= 0x2E80 && r <= 0x9FFF: // radicals, CJK symbols, kana, Bopomofo, Han
		return true
	case r >= 0xAC00 && r <= 0xD7AF: // Hangul syllables
		return true
	case r >= 0xF900 && r <= 0xFAFF: // CJK compatibility ideographs
		return true
	case r >= 0xFE30 && r <= 0xFE4F: // CJK compatibility forms
		return true
	case r >= 0xFF00 && r <= 0xFFEF: // halfwidth and fullwidth forms
		return true
	case r >= 0x20000 && r <= 0x3FFFF: // Han extensions
		return true
	}

	return false
}

// systemFontCandidate is one font file the fallback may read.
type systemFontCandidate struct {
	path  string
	bold  bool
	class fontClass
}

// fontPlatform is what candidate discovery needs from the host. Tests supply
// a fake so every OS branch runs anywhere.
type fontPlatform struct {
	goos    string
	getenv  func(string) string
	home    string
	exists  func(path string) bool
	readDir func(path string) ([]fs.DirEntry, error)
}

func hostFontPlatform() fontPlatform {
	home, _ := os.UserHomeDir()

	return fontPlatform{
		goos:   runtime.GOOS,
		getenv: os.Getenv,
		home:   home,
		exists: func(p string) bool {
			st, err := os.Stat(p)

			return err == nil && st.Mode().IsRegular()
		},
		readDir: os.ReadDir,
	}
}

// Windows font files, in preference order. One primary regular face per major
// CJK script comes first (Japanese, Simplified Chinese, Traditional Chinese,
// Korean), followed by alternate families and weights.
var (
	windowsRegularFonts = []string{
		"YuGothR.ttc", "msyh.ttc", "msjh.ttc", "malgun.ttf",
		"meiryo.ttc", "msgothic.ttc", "BIZ-UDGothicR.ttc",
		"YuGothM.ttc", "YuGothL.ttc", "simsun.ttc",
		"mingliub.ttc", "gulim.ttc",
	}
	windowsBoldFonts = []string{
		"YuGothB.ttc", "meiryob.ttc", "BIZ-UDGothicB.ttc", "msyhbd.ttc",
		"msjhbd.ttc", "malgunbd.ttf",
	}
)

// Indic font files. Nirmala UI covers every Indic script on Windows; older
// releases ship it as single .ttf files.
var (
	windowsIndicRegularFonts = []string{"Nirmala.ttc", "Nirmala.ttf", "LeelawUI.ttf"}
	windowsIndicBoldFonts    = []string{"NirmalaB.ttf"}
	darwinIndicFonts         = []string{
		"/System/Library/Fonts/Kohinoor.ttc",
		"/System/Library/Fonts/Supplemental/Devanagari Sangam MN.ttc",
	}
	// Segoe UI Emoji carries monochrome outlines beside its color layers.
	windowsEmojiFonts  = []string{"seguiemj.ttf", "seguisym.ttf"}
	darwinEmojiFonts   = []string{"/System/Library/Fonts/Apple Symbols.ttf"}
	linuxEmojiKeywords = []string{"notoemoji", "symbola", "notosanssymbols"}
	linuxIndicKeywords = []string{
		"notosansdevanagari", "notosansbengali", "notosanstamil",
		"notosanstelugu", "notosansgujarati", "notosanskannada",
		"notosansmalayalam", "notosansgurmukhi", "notosansthai", "lohit",
	}
)

// macOS font files. Arial Unicode MS is a single large TrueType face with
// broad CJK coverage on systems that still ship it.
var (
	darwinRegularFonts = []string{
		"/System/Library/Fonts/ヒラギノ角ゴシック W3.ttc",
		"/System/Library/Fonts/Hiragino Sans GB.ttc",
		"/System/Library/Fonts/PingFang.ttc",
		"/System/Library/Fonts/AppleSDGothicNeo.ttc",
		"/System/Library/Fonts/STHeiti Light.ttc",
		"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
		"/Library/Fonts/Arial Unicode.ttf",
	}
	darwinBoldFonts = []string{
		"/System/Library/Fonts/ヒラギノ角ゴシック W6.ttc",
		"/System/Library/Fonts/STHeiti Medium.ttc",
	}
)

// Linux and Android keep fonts in distribution-specific places, so the scan
// is by file name. Earlier keywords win. Noto Sans CJK ships as CFF on most
// distributions and is skipped at parse time; the TrueType families listed
// before it are what actually load there.
var (
	linuxFontRoots = []string{
		"/usr/share/fonts", "/usr/local/share/fonts", "/system/fonts",
	}
	linuxFontHomeRoots = []string{".fonts", ".local/share/fonts"}
	linuxFontKeywords  = []string{
		"droidsansfallback", "takao", "vlgothic", "ipag", "ipaex",
		"wqy", "wenquanyi", "sazanami", "notosanscjk", "notosansjp",
		"unifont",
	}
)

// wslWindowsFonts is where WSL exposes the Windows font folder.
const wslWindowsFonts = "/mnt/c/Windows/Fonts"

// systemFontCandidates lists the font files worth trying on this platform,
// regular faces first and bold faces after. Files that do not exist are
// dropped here so the lookup never pays for them.
func systemFontCandidates(plat fontPlatform) []systemFontCandidate {
	var out []systemFontCandidate

	class := classCJK
	add := func(path string, bold bool) {
		if plat.exists(path) {
			out = append(out, systemFontCandidate{path: path, bold: bold, class: class})
		}
	}

	addNamed := func(dir string, regular, bold []string) {
		for _, name := range regular {
			add(filepath.Join(dir, name), false)
		}

		for _, name := range bold {
			add(filepath.Join(dir, name), true)
		}
	}

	switch plat.goos {
	case "windows":
		root := plat.getenv("WINDIR")
		if root == "" {
			root = plat.getenv("SystemRoot")
		}

		if root == "" {
			root = `C:\Windows`
		}

		addNamed(filepath.Join(root, "Fonts"), windowsRegularFonts, windowsBoldFonts)
		class = classIndic
		addNamed(filepath.Join(root, "Fonts"), windowsIndicRegularFonts, windowsIndicBoldFonts)
		class = classEmoji
		addNamed(filepath.Join(root, "Fonts"), windowsEmojiFonts, nil)
	case "darwin", "ios":
		for _, p := range darwinRegularFonts {
			add(p, false)
		}

		for _, p := range darwinBoldFonts {
			add(p, true)
		}

		class = classIndic

		for _, p := range darwinIndicFonts {
			add(p, false)
		}

		class = classEmoji

		for _, p := range darwinEmojiFonts {
			add(p, false)
		}
	case "linux", "android", "freebsd", "openbsd", "netbsd":
		out = append(out, scanLinuxFonts(plat)...)

		// WSL sees the Windows fonts, so a Linux build running there can
		// still render Japanese.
		addNamed(wslWindowsFonts, windowsRegularFonts, windowsBoldFonts)
		class = classIndic
		addNamed(wslWindowsFonts, windowsIndicRegularFonts, windowsIndicBoldFonts)
		class = classEmoji
		addNamed(wslWindowsFonts, windowsEmojiFonts, nil)
	}

	return out
}

// fontHit is one scanned Linux font file and its keyword priority.
type fontHit struct {
	path     string
	priority int
	bold     bool
	class    fontClass
}

// linuxClass maps a keyword priority to the list it came from.
func linuxClass(priority int) fontClass {
	switch {
	case priority < len(linuxFontKeywords):
		return classCJK
	case priority < len(linuxFontKeywords)+len(linuxIndicKeywords):
		return classIndic
	default:
		return classEmoji
	}
}

// scanLinuxFonts walks the font roots for files whose name matches a CJK
// keyword, ordered by keyword priority.
func scanLinuxFonts(plat fontPlatform) []systemFontCandidate {
	roots := append([]string(nil), linuxFontRoots...)

	if plat.home != "" {
		for _, rel := range linuxFontHomeRoots {
			roots = append(roots, filepath.Join(plat.home, rel))
		}
	}

	var hits []fontHit

	var walk func(dir string, depth int)

	walk = func(dir string, depth int) {
		entries, err := plat.readDir(dir)
		if err != nil {
			return
		}

		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())

			if entry.IsDir() {
				if depth > 0 {
					walk(path, depth-1)
				}

				continue
			}

			low := strings.ToLower(entry.Name())
			if !strings.HasSuffix(low, ".ttf") && !strings.HasSuffix(low, ".ttc") &&
				!strings.HasSuffix(low, ".otf") {
				continue
			}

			keywords := slices.Concat(linuxFontKeywords, linuxIndicKeywords, linuxEmojiKeywords)
			for priority, keyword := range keywords {
				if strings.Contains(strings.ReplaceAll(low, "-", ""), keyword) {
					hits = append(hits, fontHit{
						path:     path,
						priority: priority,
						bold:     strings.Contains(low, "bold"),
						class:    linuxClass(priority),
					})

					break
				}
			}
		}
	}

	for _, root := range roots {
		walk(root, linuxScanDepth)
	}

	// Stable order: keyword priority, then path, so two runs agree.
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].priority != hits[j].priority {
			return hits[i].priority < hits[j].priority
		}

		return hits[i].path < hits[j].path
	})

	if len(hits) > systemFallbackScanMax {
		hits = hits[:systemFallbackScanMax]
	}

	out := make([]systemFontCandidate, 0, len(hits))
	for _, h := range hits {
		out = append(out, systemFontCandidate{path: h.path, bold: h.bold, class: h.class})
	}

	return out
}

// loadedSystemFont is one candidate file after its first read.
type loadedSystemFont struct {
	once  sync.Once
	done  atomic.Bool
	faces []*Font
}

// systemFallback lazily loads candidate files and answers glyph lookups.
//
// mu guards only the result map and the discovered flag. Candidate discovery
// and every file read run outside it (behind sync.Once), so a slow disk never
// blocks lookups that hit the result cache.
type systemFallback struct {
	mu           sync.Mutex
	plat         fontPlatform
	discoverOnce sync.Once
	discovered   bool
	// candidates and files are written once inside discoverOnce and read-only
	// afterwards.
	candidates  []systemFontCandidate
	files       []loadedSystemFont
	loadedCount atomic.Int32
	// results caches the answer per code point and boldness, including
	// misses, so a document full of uncovered characters scans once.
	results map[systemFallbackKey]*Font
}

type systemFallbackKey struct {
	r    rune
	bold bool
}

func newSystemFallback(plat fontPlatform) *systemFallback {
	return &systemFallback{plat: plat}
}

var hostSystemFallback = newSystemFallback(hostFontPlatform())

// FindSystemGlyph returns an operating-system face with a glyph for r, or nil
// when the fallback is off, r is outside the served sets, or no installed face
// covers it. The first call that needs a file reads it; later calls are
// memory lookups.
func FindSystemGlyph(r rune, weight int, _ bool) *Font {
	if systemFallbackOff.Load() || !systemFallbackRune(r) {
		return nil
	}

	return hostSystemFallback.find(r, weight >= fontWeightBoldMin)
}

func (s *systemFallback) find(r rune, bold bool) *Font {
	key := systemFallbackKey{r: r, bold: bold}

	s.mu.Lock()
	face, ok := s.results[key]
	s.mu.Unlock()

	if ok {
		return face
	}

	s.discoverOnce.Do(func() {
		candidates := systemFontCandidates(s.plat)
		files := make([]loadedSystemFont, len(candidates))

		s.mu.Lock()
		s.candidates = candidates
		s.files = files
		s.discovered = true
		s.mu.Unlock()
	})

	var found *Font

	// A bold request tries bold files first; a regular request tries regular
	// files first. Either falls back to the other kind rather than a box.
	for _, wantBold := range []bool{bold, !bold} {
		if found = s.scan(r, wantBold); found != nil {
			break
		}
	}

	s.mu.Lock()
	if s.results == nil || len(s.results) >= systemFallbackCacheMax {
		s.results = make(map[systemFallbackKey]*Font)
	}

	s.results[key] = found
	s.mu.Unlock()

	return found
}

// scan returns the first loaded face of the requested boldness with a glyph
// for r, loading candidate files as needed (each file is read once, outside
// the result lock).
func (s *systemFallback) scan(r rune, bold bool) *Font {
	for i, cand := range s.candidates {
		if cand.bold != bold || cand.class != classOf(r) {
			continue
		}

		file := &s.files[i]
		if !file.done.Load() {
			if s.loadedCount.Load() >= systemFallbackMaxLoaded {
				continue
			}
			file.once.Do(func() {
				faces := loadSystemFontFile(cand.path)
				file.faces = faces
				if len(faces) > 0 {
					s.loadedCount.Add(1)
				}
				file.done.Store(true)
			})
		}

		for _, face := range file.faces {
			if face.GlyphID(r) != 0 {
				return face
			}
		}
	}

	return nil
}

// loadSystemFontFile reads one file and returns its usable TrueType faces.
// Collections stop after the first usable TrueType member to avoid copying
// shared glyph tables many times; unreadable, oversized, and CFF files yield
// none.
func loadSystemFontFile(path string) []*Font {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFontBytes {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	if IsTTC(data) {
		face := extractFirstUsableTTCFace(data)
		if face == nil {
			return nil
		}
		if face.PostScriptName == "" {
			face.PostScriptName = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		return []*Font{face}
	}

	face, err := ParseTTF(data)
	if err != nil {
		return nil
	}
	if face.PostScriptName == "" {
		face.PostScriptName = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return []*Font{face}
}
