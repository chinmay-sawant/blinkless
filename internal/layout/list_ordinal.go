package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// listItemCounterName is the CSS Lists 3 counter that numbers list markers.
const listItemCounterName = "list-item"

// listItemIndex is the number a list item's marker shows. It walks the
// sibling items in order, starting from the HTML hints (<ol start>,
// <ol reversed>, <li value>). Author counter-reset, counter-set and
// counter-increment on the list-item counter win over those hints.
//
// ponytail: O(siblings) per marker, as before; cache per parent if very long
// lists show up in profiles.
func (e *engine) listItemIndex(node *html.Node) int {
	if node == nil || node.Parent == nil {
		return 1
	}

	value, step := e.listStart(node.Parent)

	for _, child := range node.Parent.Children {
		if !e.isListItem(child) {
			continue
		}

		if reset, ok := listCounterValue(e.counterResetSpec(nil, child), counterResetDefault); ok {
			value = reset
		}

		increment := step
		if spec, ok := listCounterSum(e.counterIncrementSpec(nil, child)); ok {
			increment = spec
		}

		value += increment

		if attr, ok := parseHTMLInteger(child.Attribute("value")); ok && strings.EqualFold(child.Name, "li") {
			value = attr
		}

		if set, ok := listCounterValue(e.counterSetSpec(nil, child), counterSetDefault); ok {
			value = set
		}

		if child == node {
			return value
		}
	}

	return 1
}

// listStart returns the list-item counter value before the first item of list,
// and the implicit step between items.
func (e *engine) listStart(list *html.Node) (int, int) {
	if list.Type != html.ElementNode {
		return 0, 1
	}

	before, step := 0, 1

	if strings.EqualFold(list.Name, "ol") {
		start, ok := parseHTMLInteger(list.Attribute("start"))

		if list.HasAttr("reversed") {
			step = -1

			if !ok {
				start = 0

				for _, child := range list.Children {
					if e.isListItem(child) {
						start++
					}
				}
			}
		} else if !ok {
			start = 1
		}

		before = start - step
	}

	if reset, ok := listCounterValue(e.counterResetSpec(nil, list), counterResetDefault); ok {
		before = reset
	}

	if increment, ok := listCounterSum(e.counterIncrementSpec(nil, list)); ok {
		before += increment
	}

	if set, ok := listCounterValue(e.counterSetSpec(nil, list), counterSetDefault); ok {
		before = set
	}

	return before, step
}

// isListItem reports whether node takes a number in its list.
func (e *engine) isListItem(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}

	style := e.stylePtr(node)
	if style != nil && style.Display == cssDisplayNone {
		return false
	}

	return strings.EqualFold(node.Name, "li") || (style != nil && style.Display == displayListItem)
}

// listCounterValue is the last value spec gives the list-item counter.
func listCounterValue(spec string, defaultValue int) (int, bool) {
	value, found := 0, false

	for _, op := range parseCounterList(spec, defaultValue) {
		if op.name == listItemCounterName {
			value, found = op.value, true
		}
	}

	return value, found
}

// listCounterSum adds up every list-item increment in spec.
func listCounterSum(spec string) (int, bool) {
	sum, found := 0, false

	for _, op := range parseCounterList(spec, counterIncrementDefault) {
		if op.name == listItemCounterName {
			sum, found = sum+op.value, true
		}
	}

	return sum, found
}

// parseHTMLInteger follows the HTML rules for parsing integers: leading
// whitespace, an optional sign, then digits; anything after them is ignored.
// Values outside 32 bits are invalid.
func parseHTMLInteger(raw string) (int, bool) {
	raw = strings.TrimLeft(raw, " \t\n\f\r")
	end := 0

	if end < len(raw) && (raw[end] == '-' || raw[end] == '+') {
		end++
	}

	for end < len(raw) && raw[end] >= '0' && raw[end] <= '9' {
		end++
	}

	value, err := strconv.ParseInt(raw[:end], 10, 32)

	return int(value), err == nil
}
