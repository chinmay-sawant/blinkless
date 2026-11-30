package layout

import (
	"slices"
	"sync"
)

// sharedStyleSet keeps resolved styles and the style memo alive across
// layouts of the same stylesheets and environment. An interactive page
// re-parses and re-lays out on every scroll step, so every layout used to
// start from an empty store and repeat the cascade for shapes it had resolved
// a moment earlier. The records are immutable and interned by content, and the
// memo key already names every input an element resolution reads (parent
// record, matched rules, tag, inline style, rem base, link policy), so a
// record or memo hit from an earlier layout is exactly what a fresh resolution
// would produce. The set is keyed by the remaining inputs, in sharedStyleEnv.
//
// A layout never edits the records it receives, and the set never recycles
// them: they are allocated outside the engine chunk pool. When the set grows
// past maxSharedStyleRecords it starts a new generation; layouts that still
// hold records of the old one keep them alive through their own pointers.
type sharedStyleSet struct {
	mu      sync.RWMutex
	store   styleStore
	records int
	entries map[styleMemoKey][]*styleMemoEntry
}

// sharedStyleEnv is every pass-constant input of element resolution that is
// not part of the memo key: the media type and viewport that gate rules and
// resolve viewport units, and the print link policy.
type sharedStyleEnv struct {
	media              string
	viewportW          float64
	viewportH          float64
	printLinkUnderline bool
}

const (
	// maxSharedStyleRecords bounds one set. A ResolvedStyle is about 6 KiB and
	// real pages hold tens to a few hundred distinct ones.
	maxSharedStyleRecords = 1024
	// maxSharedStyleEnvs bounds the sets one stylesheet bundle keeps, so a
	// window being resized cannot grow memory without limit.
	maxSharedStyleEnvs = 4
)

func newSharedStyleSet() *sharedStyleSet {
	set := &sharedStyleSet{}
	set.reset()

	return set
}

// reset starts a new generation. The caller holds the write lock, or the set
// is not yet published.
func (set *sharedStyleSet) reset() {
	set.store = styleStore{private: true}
	set.records = 0
	set.entries = make(map[styleMemoKey][]*styleMemoEntry)
}

// intern returns the record equal to style, storing one when none exists.
func (set *sharedStyleSet) intern(fingerprint uint64, style *ResolvedStyle) *ResolvedStyle {
	set.mu.RLock()
	stored := set.find(fingerprint, style)
	set.mu.RUnlock()

	if stored != nil {
		return stored
	}

	set.mu.Lock()
	defer set.mu.Unlock()

	if stored = set.find(fingerprint, style); stored != nil {
		return stored
	}

	if set.records >= maxSharedStyleRecords {
		set.reset()
	}

	set.records++

	return set.store.store(fingerprint, *style)
}

func (set *sharedStyleSet) find(fingerprint uint64, style *ResolvedStyle) *ResolvedStyle {
	for _, stored := range set.store.intern[fingerprint] {
		if styleInternEqual(stored, style) {
			return stored
		}
	}

	return nil
}

func (set *sharedStyleSet) memoLookup(key styleMemoKey, hits []ruleHit) *ResolvedStyle {
	set.mu.RLock()
	defer set.mu.RUnlock()

	for _, entry := range set.entries[key] {
		if ruleHitsEqual(entry.hits, hits) {
			return entry.style
		}
	}

	return nil
}

func (set *sharedStyleSet) memoInsert(key styleMemoKey, hits []ruleHit, style *ResolvedStyle) {
	set.mu.Lock()
	defer set.mu.Unlock()

	set.entries[key] = append(set.entries[key], &styleMemoEntry{hits: slices.Clone(hits), style: style})
}

// styleSetFor returns the shared set for env, creating it on first use.
func (b *sharedCompiled) styleSetFor(env sharedStyleEnv) *sharedStyleSet {
	b.mu.RLock()
	set := b.styleSets[env]
	b.mu.RUnlock()

	if set != nil {
		return set
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if set = b.styleSets[env]; set != nil {
		return set
	}

	if b.styleSets == nil {
		b.styleSets = make(map[sharedStyleEnv]*sharedStyleSet, 1)
	}

	if len(b.styleSets) >= maxSharedStyleEnvs {
		for k := range b.styleSets {
			delete(b.styleSets, k)

			break
		}
	}

	set = newSharedStyleSet()
	b.styleSets[env] = set

	return set
}

// sharedStyles returns the cross-layout style set for this pass, or nil when
// the pass must not share (container re-cascade, no sheets, test switch).
func (ctx *styleContext) sharedStyles() *sharedStyleSet {
	if ctx == nil || ctx.containers != nil || ctx.sharedStylesOff || ctx.memo.disabled {
		return nil
	}

	if ctx.sharedRuleIndex() == nil || ctx.bundle == nil {
		return nil
	}

	return ctx.bundle.styleSetFor(sharedStyleEnv{
		media: ctx.media, viewportW: ctx.viewportW, viewportH: ctx.viewportH,
		printLinkUnderline: ctx.printLinkUnderline,
	})
}
