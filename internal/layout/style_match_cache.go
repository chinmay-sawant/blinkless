package layout

import (
	"hash/maphash"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/style"
)

const maxSingleAttrCacheSize = 1024

// maxBundleTags bounds the interned tag map of one bundle; a tag past the
// bound is still returned, only not shared.
const maxBundleTags = 1024

// classAttrName is the HTML class attribute name, lower-case in the parser's
// attribute map.
const classAttrName = "class"

// maxSharedCompiledEntries bounds the cross-layout bundle map. Layouts that
// cycle through more distinct sheet sets than this simply rebuild the oldest
// work; holders keep their own bundle pointer, so eviction never invalidates
// a running layout.
const maxSharedCompiledEntries = 64

var (
	singleAttrCacheMu sync.RWMutex
	singleAttrCache   = make(map[string]string)

	sharedCompiledMu sync.Mutex
	sharedCompiledBy = make(map[string]*sharedCompiled)
)

// sharedCompiled holds the stylesheet-content artifacts that survive across
// consecutive full layouts of the same sheets: the compiled selector index
// and the interned tag strings. Both are pure functions of content that never
// changes mid-layout (the index of the sheet rules, the tags of tag names),
// so one bundle serves every layout whose sheets match. Per-document outcomes
// stay strictly per layout and never enter the bundle: matchCache entries
// (matched rules per element signature, with contextual candidates rechecked
// against the live tree) and gateCache results (media and @supports outcomes
// for the pass viewport) live on styleContext and die with it. The
// single-attribute key memo above is likewise global already: a canonical
// encoding is a pure function of the attribute value, so it needs no sheet
// key at all. The index is read-only after construction, and the tag map
// grows only under the bundle lock, so concurrent layouts share safely.
type sharedCompiled struct {
	mu sync.RWMutex
	// once guards the one-time index build outside the map lock.
	once sync.Once
	// index narrows selector matching to rules that can match a node.
	// Read-only after the bundle is published.
	index *style.RuleIndex
	// tags interns namespaced tag strings by lowercased HTML tag name.
	tags map[string]string
	// sheets retains the exact sheet set this bundle was built from. The
	// bundle key is pointer identity plus rule count, so without retention
	// a freed sheet address could be recycled by a different sheet and hit
	// a stale bundle with silently wrong styles. Retaining the sheets pins
	// their addresses while the entry lives; eviction drops the entry and
	// its sheets together, so no stale key can outlive its addresses.
	// Bounded by maxSharedCompiledEntries.
	sheets []*css.Stylesheet
	// matchSets holds the cross-layout matched-rule cache, one set per pass
	// environment (see sharedMatchEnv). Guarded by mu.
	matchSets map[sharedMatchEnv]*sharedMatchSet
	// lists holds one copy of each distinct match list by content hash.
	// Most signatures, and nearly every environment, match the same rules.
	lists map[uint64]*matchCacheEntry
	// styleSets holds the cross-layout resolved-style sets (see
	// sharedStyleSet), one per environment. Guarded by mu.
	styleSets map[sharedStyleEnv]*sharedStyleSet
}

// sharedMatchEnv is everything besides the sheets and the element signature
// that a cached selector outcome depends on: the media gate and the viewport
// the media queries are evaluated against. Two layouts with the same sheets
// and the same environment resolve every element-local selector the same
// way, so they can share matchCacheEntry values.
//
// The interaction state (focus, hover, active ids) belongs here too. The
// signature carries an element's id only when the state or a selector can
// read it, and a state-pseudo-class selector such as #a:hover counts as
// element-local because the state is constant inside one pass. Across passes
// the same signature can be hovered in one and not in the next, so the state
// selects the set.
type sharedMatchEnv struct {
	media     string
	viewportW float64
	viewportH float64
	focus     string
	hover     string
	active    string
	// contained marks the passes that measured the containers. Their lists keep
	// the rules gated by a container, which other passes drop.
	contained bool
}

// maxSharedMatchEnvs bounds the environments one bundle keeps; a window that
// is resized continuously would otherwise add one per size.
const maxSharedMatchEnvs = 8

// maxSharedMatchEntries bounds one environment's signature map. Past the
// bound new signatures stay pass-local, so memory never grows with the
// number of distinct elements a long-running document has shown.
const maxSharedMatchEntries = 8192

// maxInternedMatchLists bounds the distinct lists one bundle keeps.
const maxInternedMatchLists = 16384

var matchListSeed = maphash.MakeSeed()

// intern returns the bundle's copy of entry, adding an exact-size one when
// the content is new.
func (b *sharedCompiled) intern(entry *matchCacheEntry) *matchCacheEntry {
	var hash maphash.Hash

	hash.SetSeed(matchListSeed)

	for i, cand := range entry.cands {
		maphash.WriteComparable(&hash, cand)
		maphash.WriteComparable(&hash, entry.reusable[i])
	}

	sum := hash.Sum64()

	b.mu.Lock()
	defer b.mu.Unlock()

	if old := b.lists[sum]; old != nil {
		if slices.Equal(old.cands, entry.cands) && slices.Equal(old.reusable, entry.reusable) {
			return old
		}

		return entry
	}

	if len(b.lists) >= maxInternedMatchLists {
		return entry
	}

	if b.lists == nil {
		b.lists = make(map[uint64]*matchCacheEntry)
	}

	kept := &matchCacheEntry{cands: slices.Clone(entry.cands), reusable: slices.Clone(entry.reusable)}
	b.lists[sum] = kept

	return kept
}

// sharedMatchSet is the signature map of one environment. Entries are
// immutable after publication, so readers need the lock only for the map.
type sharedMatchSet struct {
	mu      sync.RWMutex
	entries map[matchCacheKey]*matchCacheEntry
}

func (set *sharedMatchSet) load(key matchCacheKey) *matchCacheEntry {
	set.mu.RLock()
	entry := set.entries[key]
	set.mu.RUnlock()

	return entry
}

func (set *sharedMatchSet) store(key matchCacheKey, entry *matchCacheEntry) {
	set.mu.Lock()
	if _, exists := set.entries[key]; !exists && len(set.entries) < maxSharedMatchEntries {
		set.entries[key] = entry
	}
	set.mu.Unlock()
}

// matchSetFor returns the shared signature set for env, creating it on first
// use.
func (b *sharedCompiled) matchSetFor(env sharedMatchEnv) *sharedMatchSet {
	b.mu.RLock()
	set := b.matchSets[env]
	b.mu.RUnlock()

	if set != nil {
		return set
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if set = b.matchSets[env]; set != nil {
		return set
	}

	if b.matchSets == nil {
		b.matchSets = make(map[sharedMatchEnv]*sharedMatchSet, 1)
	}

	if len(b.matchSets) >= maxSharedMatchEnvs {
		for k := range b.matchSets {
			delete(b.matchSets, k)

			break
		}
	}

	set = &sharedMatchSet{entries: make(map[matchCacheKey]*matchCacheEntry)}
	b.matchSets[env] = set

	return set
}

// sheetsCacheKey identifies one sheet set by pointer identity plus rule
// count. A changed stylesheet parses into new objects (new pointers), and an
// appended rule changes the count, so either misses the previous bundle and
// rebuilds. The bundle retains its sheets, so a key can never outlive the
// addresses it names: no recycled address can collide with a live entry.
// Callers must not mutate a parsed rule in place: ruleHit and the index hold
// rule pointers, so in-place edits need a fresh parse, the same contract the
// per-pass index already assumed.
func sheetsCacheKey(sheets []*css.Stylesheet) string {
	// One preallocated byte buffer and strconv appends: no fmt, so a layout
	// pays a single allocation for the key instead of one per sheet.
	buf := make([]byte, 0, 8+len(sheets)*(2*maxSheetKeyDigits))
	buf = strconv.AppendInt(buf, int64(len(sheets)), 10)
	buf = append(buf, ';')

	for _, sheet := range sheets {
		if sheet == nil {
			buf = append(buf, "nil;"...)

			continue
		}

		buf = strconv.AppendUint(buf, uint64(reflect.ValueOf(sheet).Pointer()), 16)
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, int64(len(sheet.Rules)), 10)
		buf = append(buf, ';')
	}

	return string(buf)
}

// maxSheetKeyDigits sizes the per-sheet share of the key buffer.
const maxSheetKeyDigits = 12

// sharedCompiledFor returns the bundle for sheets, building it once on first
// use. The bundle is published under the map lock, but the index build runs
// outside it behind the bundle's own sync.Once, so concurrent first layouts
// of one sheet set still produce exactly one index while layouts of other
// sheet sets are never blocked behind a slow build. A nil sheet set carries
// nothing worth compiling and bypasses sharing.
func sharedCompiledFor(sheets []*css.Stylesheet) *sharedCompiled {
	if len(sheets) == 0 {
		return nil
	}

	key := sheetsCacheKey(sheets)

	sharedCompiledMu.Lock()

	bundle, ok := sharedCompiledBy[key]
	if !ok {
		bundle = &sharedCompiled{
			tags:   make(map[string]string),
			sheets: sheets,
		}

		if len(sharedCompiledBy) >= maxSharedCompiledEntries {
			for k := range sharedCompiledBy {
				delete(sharedCompiledBy, k)

				break
			}
		}

		sharedCompiledBy[key] = bundle
	}

	sharedCompiledMu.Unlock()

	bundle.once.Do(func() { bundle.index = style.NewRuleIndex(bundle.sheets) })

	return bundle
}

// sharedRuleIndex returns the pass selector index, reusing the cross-layout
// bundle for this context's sheets. The bundle index is installed on the
// context so later lookups take the same fast path a per-pass build would
// have left behind.
func (ctx *styleContext) sharedRuleIndex() *style.RuleIndex {
	if ctx == nil || len(ctx.sheets) == 0 {
		return nil
	}

	if ctx.index != nil {
		return ctx.index
	}

	bundle := sharedCompiledFor(ctx.sheets)
	if bundle == nil || bundle.index == nil {
		return nil
	}

	ctx.index = bundle.index
	ctx.bundle = bundle

	return ctx.index
}

// sharedMatches returns the cross-layout signature set for this pass, or nil
// when the pass must not share. Container re-cascade passes have sets of their
// own: a gate they measure is no part of an entry, but tried at every replay.
func (ctx *styleContext) sharedMatches() *sharedMatchSet {
	if ctx.sharedMatchOff {
		return nil
	}

	if ctx.matchShared != nil {
		return ctx.matchShared
	}

	if ctx.sharedRuleIndex() == nil || ctx.bundle == nil {
		return nil
	}

	ctx.matchShared = ctx.bundle.matchSetFor(sharedMatchEnv{
		media: ctx.media, viewportW: ctx.viewportW, viewportH: ctx.viewportH,
		focus: ctx.state.Focus, hover: ctx.state.Hover, active: ctx.state.Active,
		contained: ctx.containers != nil,
	})

	return ctx.matchShared
}

// ruleHit is one selector match from the shared cascade rule walk. rule
// points into its stylesheet, so pointer identity is the exact rule identity
// the style memo keys on; ruleHit therefore stays comparable and comparable
// field-for-field.
type ruleHit struct {
	rule    *css.Rule
	a, b, c int
	// order and layer are the rule's source order and layer rank counted across
	// every sheet (see style.RuleIndex.Order). The rule's own fields restart
	// in each sheet.
	order, layer int
}

// hitFor builds the hit for one matched candidate.
func (ctx *styleContext) hitFor(cand style.RuleSel, a, b, c int) ruleHit {
	return ruleHit{
		rule: cand.Rule, a: a, b: b, c: c,
		order: ctx.index.Order(cand), layer: ctx.index.Layer(cand),
	}
}

// matchCacheKey identifies elements whose element-local selector outcomes are
// identical: the namespace-qualified tag, the full attribute set, and the
// pseudo-element pass. Classes and ids ride along inside attrs because the
// matcher reads them from the attribute map; the inline style attribute rides
// along too because attribute selectors can test for it. Ancestors, siblings,
// and measured container sizes are deliberately absent: selectors that read
// them are contextual and evaluate fresh on every lookup.
type matchCacheKey struct {
	tag    string
	attrs  string
	pseudo string
	// hovered is whether :hover matches, which an ancestor of the hovered
	// element shares with it and not with the elements that look like it.
	hovered bool
}

// matchCacheEntry is one cached signature: the pruned source-order candidates
// for the signature and which positions are guaranteed reusable hits (see
// selectorReusable). Candidates whose static gate, element-local selector, or
// element-local rightmost compound failed are omitted so replay never touches
// them again. A replay walks cands in order, emits reusable hits directly, and
// evaluates the remaining contextual candidates fresh.
type matchCacheEntry struct {
	cands    []style.RuleSel
	reusable []bool
}

// matchSignature builds the cache key for node in the pseudoElem pass. The
// attribute encoding is length-prefixed over sorted names so distinct maps
// never share a key; the tag is lowercased for HTML (whose type selectors
// match ASCII case-insensitively) and namespace-qualified so foreign elements
// never alias HTML ones.
func (ctx *styleContext) matchSignature(node *html.Node, pseudoElem string) matchCacheKey {
	return matchCacheKey{
		tag: ctx.matchTag(node), attrs: ctx.canonicalNodeAttrKey(node), pseudo: pseudoElem,
		hovered: ctx.state.Hovered(node),
	}
}

func (ctx *styleContext) canonicalClassAttrKey(value string) string {
	if ctx != nil {
		if key, cached := ctx.classKeys[value]; cached {
			return key
		}
	}

	key := canonicalSingleAttrKey(classAttrName, value)

	if ctx != nil {
		if ctx.classKeys == nil {
			ctx.classKeys = make(map[string]string)
		}

		ctx.classKeys[value] = key
	}

	return key
}

// anyID is no id a document can have: the parser replaces NUL.
const anyID = "\x00"

// idSignature returns the part of an id that selectors can tell apart, and
// whether there is any. Ids are mostly unique, so an id no selector singles out
// must not reach the signature, or no two elements would ever share one. When
// only [id] tests it, anyID stands for every id.
func (ctx *styleContext) idSignature(id string) (string, bool) {
	if ctx != nil && id != "" && (id == ctx.state.Focus || id == ctx.state.Hover || id == ctx.state.Active) {
		return id, true
	}

	index := ctx.sharedRuleIndex()
	if index == nil || index.UsesID(id) {
		return id, true
	}

	presence, value := index.IDAttrUse(id)
	if value {
		return id, true
	}

	return anyID, presence
}

// signatureAttr returns attr as it enters the signature, and whether it does.
func (ctx *styleContext) signatureAttr(attr html.Attr) (html.Attr, bool) {
	if attr.Namespace != "" {
		return attr, true
	}

	if attr.Name == "id" {
		value, keep := ctx.idSignature(attr.Value)
		attr.Value = value

		return attr, keep
	}

	return attr, ctx.attrAffectsMatch(attr.Name)
}

func (ctx *styleContext) attrAffectsMatch(name string) bool {
	switch name {
	case classAttrName:
		return true
	case "href", "disabled", "checked", "selected", "readonly", "required",
		"placeholder", "type", "dir", "lang", "open", "value", "multiple",
		"indeterminate", "hidden", "min", "max", "step", "pattern",
		"minlength", "maxlength", "novalidate", "size":
		return true
	}

	index := ctx.sharedRuleIndex()
	if index == nil {
		return true
	}

	return index.UsesAttr(name)
}

func (ctx *styleContext) canonicalSingleHTMLAttrKey(attr *html.Attr) string {
	if attr.Namespace == "" && attr.Name == classAttrName {
		return ctx.canonicalClassAttrKey(attr.Value)
	}

	kept, keep := ctx.signatureAttr(*attr)
	if !keep {
		return ""
	}

	return canonicalSingleAttrKey(kept.Key(), kept.Value)
}

func (ctx *styleContext) canonicalNodeAttrKey(node *html.Node) string {
	if node == nil {
		return ""
	}

	if node.Attrs != nil {
		return ctx.canonicalAttrKey(node.Attrs)
	}

	switch len(node.AttrList) {
	case 0:
		return ""
	case 1:
		return ctx.canonicalSingleHTMLAttrKey(&node.AttrList[0])
	default:
		return ctx.canonicalAttrListKeyFiltered(node.AttrList)
	}
}

func (ctx *styleContext) canonicalAttrListKeyFiltered(list []html.Attr) string {
	var stack [8]html.Attr
	filtered := stack[:0]
	changed := false

	for i := range list {
		attr, keep := ctx.signatureAttr(list[i])
		if !changed && (!keep || attr.Value != list[i].Value) {
			changed = true
			if len(list) > len(stack) {
				filtered = make([]html.Attr, 0, len(list))
			}
			filtered = append(filtered, list[:i]...)
		}
		if changed && keep {
			filtered = append(filtered, attr)
		}
	}

	if !changed {
		return canonicalAttrListKey(list)
	}

	switch len(filtered) {
	case 0:
		return ""
	case 1:
		return ctx.canonicalSingleHTMLAttrKey(&filtered[0])
	default:
		return canonicalAttrListKey(filtered)
	}
}

func canonicalSingleAttrKey(name, value string) string {
	if name == classAttrName {
		singleAttrCacheMu.RLock()
		cached, ok := singleAttrCache[value]
		singleAttrCacheMu.RUnlock()

		if ok {
			return cached
		}
	}

	var out strings.Builder

	out.Grow(len(name) + len(value) + attrKeyOverhead)
	writeAttrKeyInt(&out, len(name))
	out.WriteByte(':')
	out.WriteString(name)
	out.WriteByte('=')
	writeAttrKeyInt(&out, len(value))
	out.WriteByte(':')
	out.WriteString(value)
	out.WriteByte(';')
	res := out.String()

	if name == classAttrName {
		singleAttrCacheMu.Lock()
		if len(singleAttrCache) >= maxSingleAttrCacheSize {
			clear(singleAttrCache)
		}

		// value is a slice of the page source; as a long-lived map key it would
		// pin the whole old page, so key on a private copy.
		singleAttrCache[detach(value)] = res
		singleAttrCacheMu.Unlock()
	}

	return res
}

func canonicalAttrListKey(list []html.Attr) string {
	var stack [8]int

	idx := stack[:0]
	if len(list) > len(stack) {
		idx = make([]int, 0, len(list))
	}

	sizes := 0

	for i := range list {
		idx = append(idx, i)
		sizes += len(list[i].Name) + len(list[i].Value)

		if list[i].Namespace != "" {
			sizes += len(list[i].Namespace) + 1
		}
	}

	// Insertion sort on tiny lists (2..4 attrs) avoids heap allocation.
	for i := 1; i < len(idx); i++ {
		cur := idx[i]
		curKey := list[cur].Key()
		pos := i - 1

		for pos >= 0 && list[idx[pos]].Key() > curKey {
			idx[pos+1] = idx[pos]
			pos--
		}

		idx[pos+1] = cur
	}

	var out strings.Builder

	out.Grow(sizes + len(idx)*attrKeyOverhead)

	for _, i := range idx {
		name := list[i].Key()
		value := list[i].Value

		writeAttrKeyInt(&out, len(name))
		out.WriteByte(':')
		out.WriteString(name)
		out.WriteByte('=')
		writeAttrKeyInt(&out, len(value))
		out.WriteByte(':')
		out.WriteString(value)
		out.WriteByte(';')
	}

	return out.String()
}

// canonicalAttrKey interns the canonical key for one element's attributes for
// this pass. The common single-class element reads its key from the pass-local
// map after the first occurrence instead of taking the shared cache lock on
// every row of a table.
func (ctx *styleContext) canonicalAttrKey(attrs map[string]string) string {
	if ctx == nil || len(attrs) != 1 {
		return canonicalAttrKey(attrs)
	}

	value, ok := attrs[classAttrName]
	if !ok {
		return canonicalAttrKey(attrs)
	}

	if key, cached := ctx.classKeys[value]; cached {
		return key
	}

	key := canonicalAttrKey(attrs)

	if ctx.classKeys == nil {
		ctx.classKeys = make(map[string]string)
	}

	ctx.classKeys[value] = key

	return key
}

// matchTag interns the namespaced tag for one cascade pass. Element probes
// run two to three times per element (element plus ::before/::after, plus
// counter and content probes), and the matchCacheKey holds the tag string,
// so sharing one copy per distinct tag removes a concatenation per probe.
// Tags are fixed at parse time, so the interned strings never go stale; the
// per-pass ctx.matchTags map stays the unsynchronized fast path, and the
// shared bundle behind it lets consecutive layouts of the same sheets reuse
// the same interned copies.
func (ctx *styleContext) matchTag(node *html.Node) string {
	if node.Namespace != html.NamespaceHTML {
		return "foreign\x00" + strconv.Itoa(int(node.Namespace)) + "\x00" + node.Name
	}

	lowered := strings.ToLower(node.Name)

	if interned, ok := ctx.matchTags[lowered]; ok {
		return interned
	}

	if bundle := sharedCompiledFor(ctx.sheets); bundle != nil {
		return ctx.internBundleTag(bundle, lowered)
	}

	return ctx.storeMatchTag(lowered, "html\x00"+lowered)
}

// internBundleTag resolves one lowercased HTML tag through the shared bundle,
// storing the canonical copy on first sight and caching it on the pass.
func (ctx *styleContext) internBundleTag(bundle *sharedCompiled, lowered string) string {
	bundle.mu.RLock()
	interned, ok := bundle.tags[lowered]
	bundle.mu.RUnlock()

	if ok {
		return ctx.storeMatchTag(lowered, interned)
	}

	tag := "html\x00" + lowered

	bundle.mu.Lock()
	if existing, ok := bundle.tags[lowered]; ok {
		tag = existing
	} else if len(bundle.tags) < maxBundleTags {
		bundle.tags[lowered] = tag
	}
	bundle.mu.Unlock()

	return ctx.storeMatchTag(lowered, tag)
}

// storeMatchTag caches the canonical tag under lowered for this pass.
func (ctx *styleContext) storeMatchTag(lowered, tag string) string {
	if ctx.matchTags == nil {
		ctx.matchTags = make(map[string]string)
	}

	ctx.matchTags[lowered] = tag

	return tag
}

// canonicalAttrKey encodes the full attribute map with length-prefixed,
// sorted names so the key is exact and map-iteration order never leaks in.
// Single-attribute elements skip the name slice and the sort; the builder is
// pre-sized so the common shapes allocate exactly the result string.
func canonicalAttrKey(attrs map[string]string) string {
	switch len(attrs) {
	case 0:
		return ""
	case 1:
		for name, value := range attrs {
			if name == classAttrName {
				singleAttrCacheMu.RLock()
				cached, ok := singleAttrCache[value]
				singleAttrCacheMu.RUnlock()

				if ok {
					return cached
				}
			}

			var out strings.Builder

			out.Grow(len(name) + len(value) + attrKeyOverhead)
			writeAttrKeyInt(&out, len(name))
			out.WriteByte(':')
			out.WriteString(name)
			out.WriteByte('=')
			writeAttrKeyInt(&out, len(value))
			out.WriteByte(':')
			out.WriteString(value)
			out.WriteByte(';')
			res := out.String()

			if name == classAttrName {
				singleAttrCacheMu.Lock()
				if len(singleAttrCache) >= maxSingleAttrCacheSize {
					clear(singleAttrCache)
				}

				singleAttrCache[value] = res
				singleAttrCacheMu.Unlock()
			}

			return res
		}
	}

	names := make([]string, 0, len(attrs))

	sizes := 0

	for name, value := range attrs {
		names = append(names, name)
		sizes += len(name) + len(value)
	}

	slices.Sort(names)

	var out strings.Builder

	out.Grow(sizes + len(names)*attrKeyOverhead)

	for _, name := range names {
		value := attrs[name]
		writeAttrKeyInt(&out, len(name))
		out.WriteByte(':')
		out.WriteString(name)
		out.WriteByte('=')
		writeAttrKeyInt(&out, len(value))
		out.WriteByte(':')
		out.WriteString(value)
		out.WriteByte(';')
	}

	return out.String()
}

// attrKeyOverhead is the separator and length-prefix budget per attribute in
// a canonical attribute key (two length fields plus ":…=…:;" framing).
const attrKeyOverhead = 8

// attrKeyBase is the decimal base for the length prefixes in a canonical
// attribute key.
const attrKeyBase = 10

// writeAttrKeyInt appends n in decimal without the strconv.Itoa allocation
// on the per-element match-signature path.
func writeAttrKeyInt(out *strings.Builder, n int) {
	var buf [20]byte

	out.Write(strconv.AppendInt(buf[:0], int64(n), attrKeyBase))
}

// matchedRules walks sheets with the cascade's gates (media, @container,
// selector match, specificity). pseudoElem != "" matches ::before/::after
// shapes instead of the element (pseudo-content path).
func (ctx *styleContext) matchedRules(node *html.Node, pseudoElem string) []ruleHit {
	if ctx == nil {
		return nil
	}

	if ctx.pollContext() {
		return nil
	}

	index := ctx.sharedRuleIndex()
	if index == nil {
		return nil
	}

	if node == nil {
		ctx.ruleCands = index.Candidates(ctx.ruleCands[:0], node, pseudoElem)
		ctx.ruleCands = style.SortCandidates(ctx.ruleCands)

		empty := matchCacheKey{}

		return ctx.scanMatches(node, pseudoElem, empty, false)
	}

	key := ctx.matchSignature(node, pseudoElem)
	if entry := ctx.matchCache[key]; entry != nil {
		return ctx.replayMatches(entry, node, pseudoElem)
	}

	if set := ctx.sharedMatches(); set != nil {
		if entry := set.load(key); entry != nil {
			ctx.storeMatchEntry(key, entry)

			return ctx.replayMatches(entry, node, pseudoElem)
		}
	}

	ctx.ruleCands = index.Candidates(ctx.ruleCands[:0], node, pseudoElem)
	ctx.ruleCands = style.SortCandidates(ctx.ruleCands)

	return ctx.scanMatches(node, pseudoElem, key, true)
}

// scanMatches evaluates the sorted ctx.ruleCands with the cascade's gates and
// selector matching, in source order. On a cacheable lookup it also records
// the reusable selector hits for the signature entry, so a replay can skip
// their gates and matching while keeping cascade order and specificity
// identical.
func (ctx *styleContext) scanMatches(
	node *html.Node, pseudoElem string, key matchCacheKey, cache bool,
) []ruleHit {
	hits := ctx.ruleHits[:0]

	var entry *matchCacheEntry
	if cache {
		entry = &matchCacheEntry{}
	}

	for _, cand := range ctx.ruleCands {
		if ctx.pollContext() {
			return nil
		}

		rule := cand.Rule
		if !ctx.staticGateMatches(rule) {
			continue
		}

		sel := rule.Selectors[cand.Sel]

		if entry != nil {
			if ctx.selectorReusable(rule, sel) {
				if ctx.containerGateMatches(node, rule) && ctx.selectorMatches(sel, node, pseudoElem) {
					a, b, c := css.Specificity(sel)
					hits = append(hits, ctx.hitFor(cand, a, b, c))
					entry.cands = append(entry.cands, cand)
					entry.reusable = append(entry.reusable, true)
				}

				continue
			}

			if len(sel.Parts) > 0 && css.SelectorPartIsElementLocal(sel.Parts[len(sel.Parts)-1]) &&
				!ctx.state.MatchesRightmost(sel, node, pseudoElem) {
				continue
			}

			entry.cands = append(entry.cands, cand)
			entry.reusable = append(entry.reusable, false)
		}

		if !ctx.classesAboveMatch(cand, node) || !ctx.containerGateMatches(node, rule) {
			continue
		}

		if !ctx.selectorMatches(sel, node, pseudoElem) {
			continue
		}

		a, b, c := css.Specificity(sel)
		hits = append(hits, ctx.hitFor(cand, a, b, c))
	}

	ctx.ruleHits = hits

	if entry != nil {
		if ctx.bundle != nil {
			entry = ctx.bundle.intern(entry)
		}

		ctx.storeMatchEntry(key, entry)

		if set := ctx.sharedMatches(); set != nil {
			set.store(key, entry)
		}
	}

	return hits
}

const (
	matchCacheInitCap          = 64
	maxPooledMatchCacheEntries = 4096
)

var matchCachePool = sync.Pool{
	New: func() any {
		return make(map[matchCacheKey]*matchCacheEntry, matchCacheInitCap)
	},
}

// storeMatchEntry records a finished scan under key, allocating the pass
// cache on first use. Split from scanMatches so the hot scan stays flat.
func (ctx *styleContext) storeMatchEntry(key matchCacheKey, entry *matchCacheEntry) {
	if ctx.matchCache == nil {
		ctx.matchCache = matchCachePool.Get().(map[matchCacheKey]*matchCacheEntry)
	}

	ctx.matchCache[key] = entry
}

func (ctx *styleContext) releaseMatchCache() {
	if ctx == nil || ctx.matchCache == nil {
		return
	}

	if len(ctx.matchCache) <= maxPooledMatchCacheEntries {
		clear(ctx.matchCache)
		matchCachePool.Put(ctx.matchCache)
	}

	ctx.matchCache = nil
}

// replayMatches replays a cached signature: reusable hits emit directly and
// remaining contextual candidates evaluate fresh. Both sides walk the stored
// source-order candidates, so the merged sequence (and therefore the cascade)
// is identical to a fresh scan.
func (ctx *styleContext) replayMatches(
	entry *matchCacheEntry, node *html.Node, pseudoElem string,
) []ruleHit {
	hits := ctx.ruleHits[:0]

	for i, cand := range entry.cands {
		if ctx.pollContext() {
			return nil
		}

		sel := cand.Rule.Selectors[cand.Sel]
		if entry.reusable[i] {
			a, b, c := css.Specificity(sel)
			hits = append(hits, ctx.hitFor(cand, a, b, c))

			continue
		}

		if !ctx.classesAboveMatch(cand, node) || !ctx.containerGateMatches(node, cand.Rule) {
			continue
		}

		if !ctx.selectorMatches(sel, node, pseudoElem) {
			continue
		}

		a, b, c := css.Specificity(sel)
		hits = append(hits, ctx.hitFor(cand, a, b, c))
	}

	ctx.ruleHits = hits

	return hits
}

// classesAboveMatch reports whether the ancestors of node may have the classes
// the selector needs there. Most contextual selectors of a large sheet belong to
// some other part of the page, and this turns them down without a walk.
func (ctx *styleContext) classesAboveMatch(cand style.RuleSel, node *html.Node) bool {
	need := ctx.sharedRuleIndex().NeedsAbove(cand)
	if need == nil || node == nil {
		return true
	}

	return ctx.classesFrom(node.Parent).Holds(need)
}

// classesFrom returns the classes of node and its ancestors, kept for the pass.
func (ctx *styleContext) classesFrom(node *html.Node) *style.ClassSet {
	if node == nil {
		return &style.ClassSet{}
	}

	if ctx.classesAt == node {
		return ctx.classesOf
	}

	set, ok := ctx.classSets[node]
	if !ok {
		set = new(style.ClassSet)
		*set = *ctx.classesFrom(node.Parent)
		set.AddClasses(node)

		if ctx.classSets == nil {
			ctx.classSets = make(map[*html.Node]*style.ClassSet)
		}

		ctx.classSets[node] = set
	}

	ctx.classesAt, ctx.classesOf = node, set

	return set
}

// selectorReusable reports whether one candidate's outcome is a pure function
// of the element signature for this pass: an element-local selector (see
// css.SelectorIsElementLocal) whose container gate cannot vary per element.
// Media and @supports gates are pass-constant and fold into every cached
// outcome. A container-gated rule is reusable only on passes without measured
// containers, where its gate fails uniformly.
func (ctx *styleContext) selectorReusable(rule *css.Rule, sel css.Selector) bool {
	if rule.Container != nil && ctx.containers != nil {
		return false
	}

	return css.SelectorIsElementLocal(sel)
}

// staticGateMatches reports whether one rule passes the node-independent
// gates: the media query and the @supports condition. Both read only
// pass-constant state, so the outcome is memoized per rule for the pass and
// shared by every element the pass resolves.
func (ctx *styleContext) staticGateMatches(rule *css.Rule) bool {
	if ok, found := ctx.gateCache[rule]; found {
		return ok
	}

	pass := css.MediaMatches(rule.Media, ctx.media, ctx.viewportW, ctx.viewportH) &&
		(rule.Supports == nil || css.SupportsMatches(rule.Supports, engineSupportsProperty))

	if ctx.gateCache == nil {
		ctx.gateCache = make(map[*css.Rule]bool)
	}

	ctx.gateCache[rule] = pass

	return pass
}
