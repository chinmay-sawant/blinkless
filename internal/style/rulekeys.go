package style

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// keyKind says which bucket a ruleKey names.
type keyKind uint8

const (
	keyUniversal keyKind = iota
	keyID
	keyClass
	keyTag
	keyRoot
)

// ruleKey is something an element must have for a selector to match it.
type ruleKey struct {
	kind keyKind
	name string
}

// maxRuleKeys bounds the buckets one selector is filed under.
const maxRuleKeys = 16

// ruleKeys returns the keys of one rightmost compound. An element it matches
// has at least one of them, so filing the selector under each is enough.
func ruleKeys(part css.SelectorPart) []ruleKey {
	switch {
	case part.ID != "":
		return []ruleKey{{keyID, part.ID}}
	case len(part.Classes) > 0:
		return []ruleKey{{keyClass, part.Classes[0]}}
	case part.Tag != "" && part.Tag != "*":
		return []ruleKey{{keyTag, strings.ToLower(part.Tag)}}
	}

	for i := range part.Pseudos {
		pseudo := &part.Pseudos[i]
		if pseudo.Name == "root" {
			return []ruleKey{{keyRoot, ""}}
		}

		if keys := listKeys(pseudo); keys != nil {
			return keys
		}
	}

	return []ruleKey{{keyUniversal, ""}}
}

// listKeys returns the keys of an :is() or :where() list, or nil when one of
// its selectors can match an element of any kind.
func listKeys(pseudo *css.PseudoClass) []ruleKey {
	if pseudo.Name != "is" && pseudo.Name != "where" {
		return nil
	}

	var out []ruleKey

	for i := range pseudo.Is {
		parts := pseudo.Is[i].Parts
		if len(parts) == 0 {
			return nil
		}

		for _, key := range ruleKeys(parts[len(parts)-1]) {
			if key.kind == keyUniversal || len(out) == maxRuleKeys {
				return nil
			}

			if !containsKey(out, key) {
				out = append(out, key)
			}
		}
	}

	return out
}

func containsKey(keys []ruleKey, key ruleKey) bool {
	for _, have := range keys {
		if have == key {
			return true
		}
	}

	return false
}

// ClassSet is a set of class names that may answer yes for a name it does not
// hold, and never no for one it does.
type ClassSet [4]uint64

const (
	classSetBits = 256
	wordBits     = 64
	fnvOffset    = 2166136261
	fnvPrime     = 16777619
)

func (set *ClassSet) add(name string) {
	hash := uint32(fnvOffset)
	for i := range len(name) {
		hash = (hash ^ uint32(name[i])) * fnvPrime
	}

	bit := (hash ^ hash>>16) % classSetBits
	set[bit/wordBits] |= 1 << (bit % wordBits)
}

// Holds reports whether set may hold every name of other.
func (set *ClassSet) Holds(other *ClassSet) bool {
	return other[0]&^set[0] == 0 && other[1]&^set[1] == 0 && other[2]&^set[2] == 0 && other[3]&^set[3] == 0
}

// AddClasses adds the classes of node.
func (set *ClassSet) AddClasses(node *html.Node) {
	forEachClass(node.Attribute("class"), set.add)
}

// classesAbove returns the classes a selector needs on ancestors of the element
// it matches. A compound left of a sibling combinator is no ancestor, but what
// is further left of it is one again, since siblings share their ancestors.
func classesAbove(sel css.Selector) ClassSet {
	var set ClassSet

	for i := len(sel.Parts) - 2; i >= 0; i-- { //nolint:mnd // the last compound is the element
		if comb := sel.Parts[i+1].Combinator; comb != "+" && comb != "~" {
			addPartClasses(&set, sel.Parts[i])
		}
	}

	return set
}

// addPartClasses adds the classes any element has that part matches. A list
// with a single selector, as nesting makes of "&", counts like the selector.
func addPartClasses(set *ClassSet, part css.SelectorPart) {
	for _, name := range part.Classes {
		set.add(name)
	}

	for i := range part.Pseudos {
		pseudo := &part.Pseudos[i]
		if (pseudo.Name == "is" || pseudo.Name == "where") && len(pseudo.Is) == 1 && len(pseudo.Is[0].Parts) > 0 {
			parts := pseudo.Is[0].Parts
			addPartClasses(set, parts[len(parts)-1])
		}
	}
}
