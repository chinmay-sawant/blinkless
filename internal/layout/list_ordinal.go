package layout

import (
	"slices"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// listItemCounterName is the CSS Lists 3 counter that numbers list markers.
const listItemCounterName = "list-item"

// listItemIndex is the number a list item's marker shows: the value of the
// list-item counter at that item, the same number counter(list-item) prints.
// One walk numbers the whole document, so long lists stay linear.
func (e *engine) listItemIndex(node *html.Node) int {
	if node == nil || node.Parent == nil {
		return 1
	}

	root := documentRoot(node)
	if e.counterCache.ordinalRoot != root {
		e.counterCache.ordinalRoot = root
		e.counterCache.ordinals = make(map[*html.Node]int)
		e.numberListItems(root, newCounterMap())
	}

	if value, ok := e.counterCache.ordinals[node]; ok {
		return value
	}

	return 1
}

// numberListItems records the list-item counter value of every list item.
func (e *engine) numberListItems(node *html.Node, counters *counterMap) {
	var pushes []string

	isElement := node.Type == html.ElementNode
	depth := len(counters.listSteps)

	if isElement {
		if style := e.stylePtr(node); style != nil && style.Display == cssDisplayNone {
			return
		}

		pushes = e.enterCounters(nil, node, counters)

		if e.isListItem(node) {
			// A list that is itself an item has already opened its own scope.
			values := counters.byName[listItemCounterName]
			e.counterCache.ordinals[node] = values[len(values)-1-(len(counters.listSteps)-depth)]
		}
	}

	for _, child := range node.Children {
		e.numberListItems(child, counters)
	}

	counters.pop(pushes)
	counters.listSteps = counters.listSteps[:depth]
}

// enterCounters applies one element's counter properties, including the
// list-item numbering HTML implies. It returns the scopes to pop when the
// element closes.
//
// A list (<ol>, <ul>, <menu>, or else the parent of a stray item) opens a
// list-item scope. Items anywhere inside it count in that scope, however
// deeply they are wrapped. Author list-item counter properties win over the
// HTML attributes.
func (e *engine) enterCounters(ctx *styleContext, node *html.Node, counters *counterMap) []string {
	reset := e.counterResetSpec(ctx, node)
	increment := e.counterIncrementSpec(ctx, node)
	set := e.counterSetSpec(ctx, node)

	isItem := e.isListItem(node)
	isList := isListElement(node) ||
		(len(counters.listSteps) == 0 && slices.ContainsFunc(node.Children, e.isListItem))

	var outer []int // list-item scopes before this element's own counters
	if isItem || isList {
		outer = slices.Clone(counters.byName[listItemCounterName])
	}

	// CSS Lists 3: reset, then increment, then set on the same element.
	pushes := counters.applyReset(reset)
	counters.applyIncrement(increment)
	counters.applySet(set)

	if !isItem && !isList {
		return pushes
	}

	// Redo the list-item counter with the HTML rules.
	pushes = slices.DeleteFunc(pushes, func(name string) bool { return name == listItemCounterName })

	if isItem {
		if len(outer) == 0 {
			outer = []int{0}
		}

		step := 1
		if depth := len(counters.listSteps); depth > 0 {
			step = counters.listSteps[depth-1]
		}

		value := outer[len(outer)-1]
		if to, ok := listCounterValue(reset); ok {
			value = to
		}

		if by, ok := listCounterSum(increment); ok {
			step = by
		}

		value += step

		if attr, ok := parseHTMLInteger(node.Attribute("value")); ok && strings.EqualFold(node.Name, "li") {
			value = attr
		}

		if to, ok := listCounterValue(set); ok {
			value = to
		}

		outer[len(outer)-1] = value
	}

	if isList {
		before, step := e.listStart(node)
		outer = append(outer, before)
		counters.listSteps = append(counters.listSteps, step)
		pushes = append(pushes, listItemCounterName)
	}

	counters.byName[listItemCounterName] = outer

	return pushes
}

func isListElement(node *html.Node) bool {
	return node.Type == html.ElementNode && (strings.EqualFold(node.Name, "ol") ||
		strings.EqualFold(node.Name, "ul") || strings.EqualFold(node.Name, "menu"))
}

// countListItems counts the items numbered by list, skipping nested lists.
func (e *engine) countListItems(node *html.Node) int {
	count := 0

	for _, child := range node.Children {
		if child.Type != html.ElementNode {
			continue
		}

		if style := e.stylePtr(child); style != nil && style.Display == cssDisplayNone {
			continue
		}

		if e.isListItem(child) {
			count++
		}

		if !isListElement(child) {
			count += e.countListItems(child)
		}
	}

	return count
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
				start = e.countListItems(list)
			}
		} else if !ok {
			start = 1
		}

		before = start - step
	}

	if reset, ok := listCounterValue(e.counterResetSpec(nil, list)); ok {
		before = reset
	}

	if increment, ok := listCounterSum(e.counterIncrementSpec(nil, list)); ok {
		before += increment
	}

	if set, ok := listCounterValue(e.counterSetSpec(nil, list)); ok {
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

// listCounterValue is the last value a counter-reset or counter-set spec gives
// the list-item counter. Both default to the same number.
func listCounterValue(spec string) (int, bool) {
	value, found := 0, false

	for _, op := range parseCounterList(spec, counterResetDefault) {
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

// romanMax is the largest number the CSS roman counter styles write.
const romanMax = 3999

// formatCounter writes value in a counter style, for list markers and for
// counter() and counters(). Unknown styles print as decimal.
func formatCounter(value int, style string) string {
	switch strings.ToLower(style) {
	case cssDisplayNone:
		return ""
	case listStyleDisc:
		return bulletDisc
	case listStyleCircle:
		return "\u25E6"
	case listStyleSquare:
		return "\u25AA"
	case listStyleDecimalZero:
		// Pads to two characters; a minus sign counts as one.
		if value >= 0 && value < 10 {
			return "0" + strconv.Itoa(value)
		}
	case listStyleLowerAlpha, listStyleLowerLatin:
		return alphaMarker(value, false)
	case listStyleUpperAlpha, listStyleUpperLatin:
		return alphaMarker(value, true)
	case listStyleLowerRoman:
		return romanMarker(value, false)
	case listStyleUpperRoman:
		return romanMarker(value, true)
	}

	return strconv.Itoa(value)
}

func alphaMarker(node int, upper bool) string {
	if node < 1 {
		return strconv.Itoa(node) // out of range: decimal, as in CSS
	}

	var chars []byte

	for node > 0 {
		node--

		ch := byte('a' + (node % alphaBase))
		if upper {
			ch = byte('A' + (node % alphaBase))
		}

		chars = append(chars, ch)
		node /= alphaBase
	}

	for i, j := 0, len(chars)-1; i < j; i, j = i+1, j-1 {
		chars[i], chars[j] = chars[j], chars[i]
	}

	return string(chars)
}

func romanMarker(node int, upper bool) string {
	if node < 1 || node > romanMax {
		return strconv.Itoa(node) // out of range: decimal, as in CSS
	}

	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}

	var boxNode strings.Builder

	for i, v := range vals {
		for node >= v {
			boxNode.WriteString(syms[i])

			node -= v
		}
	}

	s := boxNode.String()
	if upper {
		return strings.ToUpper(s)
	}

	return s
}
