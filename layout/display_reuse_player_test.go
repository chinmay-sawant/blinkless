package layout

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
)

// The player of the reuse tests. It lays every frame of a script out on top of
// the display before it and compares the result with a layout from nothing.

// reuseRunStats counts what the reusing layouts of a run did.
type reuseRunStats struct {
	steps, reused, recolored, moved, cells, patched int
}

// reusePlayer runs a script.
type reusePlayer struct {
	script *reuseScript
	stats  *reuseRunStats
	prev   *Display
	doc    *html.Document // the tree prev shows
	frame  *reuseFrame
	failed string // a patch that stopped with a panic
}

// play returns the first difference to a fresh layout and the frame it is in.
func (s *reuseScript) play(stats *reuseRunStats) (failed int, problem string) {
	at := 0

	defer func() {
		if caught := recover(); caught != nil {
			failed, problem = at, fmt.Sprintf("panic: %v\n%s", caught, debug.Stack())
		}
	}()

	player := &reusePlayer{script: s, stats: stats}

	for at = range s.frames {
		if problem = player.step(s.frames[at]); problem != "" {
			return at, problem
		}
	}

	return 0, ""
}

func (p *reusePlayer) style(doc *html.Document, frame *reuseFrame) (*css.Document, error) {
	return css.Apply(context.Background(), doc, css.Options{
		WidthPx: frame.width, HeightPx: 500, Hover: frame.hover, Focus: frame.focus, Active: frame.active,
	})
}

func (p *reusePlayer) layout(doc *html.Document, frame *reuseFrame, previous *Display) (*Display, error) {
	styled, err := p.style(doc, frame)
	if err != nil {
		return nil, err
	}

	options := p.script.opts
	options.Previous = previous

	return DisplayListOptions(context.Background(), styled, options)
}

func (p *reusePlayer) step(frame *reuseFrame) string {
	if p.prev != nil {
		if p.patch(frame.patches); p.failed != "" {
			return p.failed
		}
	}

	source := []byte(frame.source(p.script.rules))

	doc, err := html.Parse(source)
	if err != nil {
		return "parse: " + err.Error()
	}

	got, err := p.layout(doc, frame, p.prev)
	if err != nil {
		return "reusing layout: " + err.Error()
	}

	p.prev.Release()

	other, err := html.Parse(source)
	if err != nil {
		return "parse: " + err.Error()
	}

	want, err := p.layout(other, frame, nil)
	if err != nil {
		return "fresh layout: " + err.Error()
	}

	if p.frame != nil {
		p.stats.count(got.ReuseCounts(), len(frame.patches) > 0)
	}

	problem := diffDisplays(got, want)
	want.Release()
	p.prev, p.doc, p.frame = got, doc, frame

	return problem
}

func (s *reuseRunStats) count(counts ReuseCounts, patched bool) {
	s.steps++

	for _, item := range []struct {
		hit bool
		sum *int
	}{
		{counts.Reused+counts.Cells > 0, &s.reused}, {counts.Recolored > 0, &s.recolored}, {counts.Moved > 0, &s.moved},
		{counts.Cells > 0, &s.cells}, {patched, &s.patched},
	} {
		if item.hit {
			*item.sum++
		}
	}
}

// patch edits the displayed tree and patches the display, as a host does
// without running its template. A refused patch leaves the tree edited. The
// engine turns a panic inside a patch into a refusal, which is a defect here.
func (p *reusePlayer) patch(patches []reusePatch) {
	ctx := context.Background()
	options := p.script.opts

	for _, patch := range patches {
		if patch.attr == "" {
			p.doc.SetText(patch.id, patch.value)
		} else {
			p.doc.SetAttribute(patch.id, patch.attr, patch.value)
		}

		styled, err := p.style(p.doc, p.frame)
		if err != nil {
			continue
		}

		var next *Display

		switch patch.kind {
		case 0, 1:
			if next, err = RelayoutElements(ctx, styled, p.prev, []string{patch.id}, options); p.refused(patch, err) {
				continue
			}
		case 2:
			result, relayoutErr := RelayoutElement(ctx, styled, p.prev, patch.id, options)
			if p.refused(patch, relayoutErr) {
				continue
			}

			next = result.Display
		default:
			overrides := []Override{{Property: "width", Value: "66px"}}

			result, relayoutErr := RelayoutElementWithOverrides(ctx, styled, p.prev, patch.id, overrides, options)
			if p.refused(patch, relayoutErr) {
				continue
			}

			next = result.Display
		}

		if next != p.prev {
			p.prev.Release()
			p.prev = next
		}
	}
}

func (p *reusePlayer) refused(patch reusePatch, err error) bool {
	if err != nil && strings.Contains(err.Error(), "panic") {
		p.failed = fmt.Sprintf("patch %+v: %v", patch, err)
	}

	return err != nil
}

// reuseDiffSkip names the fields that are identity or scratch, by type.
var reuseDiffSkip = map[string]map[string]bool{
	"box": {
		"deferredChrome": true, "extraDeferredChrome": true, "preorderRank": true, "chromeStart": true, "chromeEnd": true,
		"hasChromeSpan": true, "reuseIdx": true, "motionParent": true, "clipCut": true,
	},
	"Display": {"result": true, "ownsBoxes": true, "boxByID": true},
}

// reuseDiffTolerance is in points, and relative for the coordinates a forced
// break makes on a canvas without pages (1e12).
const (
	reuseDiffTolerance = 1e-6
	reuseDiffRelative  = 1e-15
)

// sameReuseFloat compares two numbers. Layout rounds the layers of a shadow to
// 1/64 point, and a layer halfway between two steps can go either way.
func sameReuseFloat(got, want float64) bool {
	const step = 1.0 / 64

	diff := math.Abs(got - want)
	onGrid := math.Mod(got, step) == 0 && math.Mod(want, step) == 0

	return diff <= max(reuseDiffTolerance, reuseDiffRelative*math.Abs(want)) || onGrid && diff == step
}

// reuseDiff compares two values of one type, unexported fields included.
type reuseDiff struct {
	seen map[[2]uintptr]bool
}

// diffDisplays returns the first difference of two displays and of the box
// trees they retain.
func diffDisplays(got, want *Display) string {
	diff := &reuseDiff{seen: map[[2]uintptr]bool{}}
	if problem := diff.values("display", reflect.ValueOf(got).Elem(), reflect.ValueOf(want).Elem()); problem != "" {
		return problem
	}

	left, right := reflect.ValueOf(got.result).Elem(), reflect.ValueOf(want.result).Elem()
	for _, name := range []string{"root", "boxes", "Height", "MaxContentX", "HasFragmentLinks", "nextOpID"} {
		if problem := diff.values("result."+name, left.FieldByName(name), right.FieldByName(name)); problem != "" {
			return problem
		}
	}

	return ""
}

func (d *reuseDiff) values(path string, left, right reflect.Value) string {
	switch left.Kind() {
	case reflect.Float64, reflect.Float32:
		if !sameReuseFloat(left.Float(), right.Float()) || math.IsNaN(left.Float()) != math.IsNaN(right.Float()) {
			return fmt.Sprintf("%s is %v, want %v", path, left.Float(), right.Float())
		}
	case reflect.Pointer:
		return d.pointers(path, left, right)
	case reflect.Struct:
		return d.structs(path, left, right)
	case reflect.Slice, reflect.Array:
		if left.Len() != right.Len() {
			return fmt.Sprintf("%s has %d entries, want %d", path, left.Len(), right.Len())
		}

		for idx := range left.Len() {
			if problem := d.values(path+"["+strconv.Itoa(idx)+"]", left.Index(idx), right.Index(idx)); problem != "" {
				return problem
			}
		}
	case reflect.Map:
		return d.maps(path, left, right)
	case reflect.Func, reflect.Interface, reflect.Chan:
		if left.IsNil() != right.IsNil() {
			return path + ": only one side is set"
		}
	default:
		if !left.Equal(right) {
			return fmt.Sprintf("%s is %v, want %v", path, left, right)
		}
	}

	return ""
}

func (d *reuseDiff) maps(path string, left, right reflect.Value) string {
	if left.Len() != right.Len() {
		return fmt.Sprintf("%s has %d keys, want %d", path, left.Len(), right.Len())
	}

	for _, key := range left.MapKeys() {
		other := right.MapIndex(key)
		if !other.IsValid() {
			return fmt.Sprintf("%s: key %v is extra", path, key)
		}

		if problem := d.values(path+"["+key.String()+"]", left.MapIndex(key), other); problem != "" {
			return problem
		}
	}

	return ""
}

func (d *reuseDiff) pointers(path string, left, right reflect.Value) string {
	pair := [2]uintptr{left.Pointer(), right.Pointer()}
	if pair[0] == pair[1] || d.seen[pair] {
		return ""
	}

	if left.Type().Elem().Name() == "opExtra" {
		// Nil stands for the zero payload.
		if left.IsNil() {
			left = reflect.New(left.Type().Elem())
		}

		if right.IsNil() {
			right = reflect.New(right.Type().Elem())
		}
	}

	if left.IsNil() || right.IsNil() {
		return fmt.Sprintf("%s: nil is %v, want %v", path, left.IsNil(), right.IsNil())
	}

	d.seen[pair] = true

	return d.values(path, left.Elem(), right.Elem())
}

func (d *reuseDiff) structs(path string, left, right reflect.Value) string {
	kind := left.Type()

	if kind.Name() == "Node" {
		for _, name := range []string{"Name", "Text"} {
			if problem := d.values(path+"."+name, left.FieldByName(name), right.FieldByName(name)); problem != "" {
				return problem
			}
		}

		return ""
	}

	// Where the range of a box without operations points says nothing.
	emptyRange := kind.Name() == "box" && left.FieldByName("opEnd").Int() < left.FieldByName("opStart").Int() &&
		right.FieldByName("opEnd").Int() < right.FieldByName("opStart").Int()
	skip := reuseDiffSkip[kind.Name()]

	for idx := range left.NumField() {
		name := kind.Field(idx).Name
		if skip[name] || emptyRange && (name == "opStart" || name == "opEnd") {
			continue
		}

		if problem := d.values(path+"."+name, left.Field(idx), right.Field(idx)); problem != "" {
			return problem
		}
	}

	return ""
}

// reduce shrinks a failing script while it still fails, for the report.
func (s *reuseScript) reduce(deadline time.Time) *reuseScript {
	best := s
	try := func(change func(next *reuseScript)) bool {
		if time.Now().After(deadline) {
			return false
		}

		next := best.clone()
		change(next)

		at, problem := next.play(&reuseRunStats{})
		if problem == "" {
			return false
		}

		next.frames = next.frames[:at+1]
		best = next

		return true
	}

	for progress := true; progress; {
		progress = false

		for at := len(best.frames) - 2; at >= 0; at-- {
			if at < len(best.frames)-1 {
				progress = try(func(next *reuseScript) { next.frames = slices.Delete(next.frames, at, at+1) }) || progress
			}
		}

		for at := len(best.rules) - 1; at >= 0; at-- {
			progress = try(func(next *reuseScript) { next.rules = slices.Delete(next.rules, at, at+1) }) || progress
		}

		for _, part := range best.parts() {
			progress = try(func(next *reuseScript) { next.cut(part) }) && part.shrinks() || progress
		}
	}

	return best
}

// reusePart is something reduce can cut out of every frame.
type reusePart struct {
	key                 int
	class, attr         string
	text, state, unwrap bool
	patch               int
}

// shrinks reports a cut that cannot succeed again on its own result.
func (p reusePart) shrinks() bool { return !p.state && !p.text }

func (s *reuseScript) parts() []reusePart {
	parts := []reusePart{{state: true}}
	seen := map[reusePart]bool{}
	add := func(part reusePart) {
		if !seen[part] {
			seen[part] = true
			parts = append(parts, part)
		}
	}

	for at, frame := range s.frames {
		for idx := range frame.patches {
			add(reusePart{patch: at*16 + idx + 1})
		}

		frame.root.walk(nil, func(node, _ *reuseDocNode) {
			add(reusePart{key: node.key})

			if len(node.kids) > 0 {
				add(reusePart{key: node.key, unwrap: true})
			}

			for _, class := range node.classes {
				add(reusePart{key: node.key, class: class})
			}

			for _, attr := range node.attrs {
				add(reusePart{key: node.key, attr: attr[0]})
			}

			if len(node.text) > 1 {
				add(reusePart{key: node.key, text: true})
			}
		})
	}

	return parts
}

func (s *reuseScript) cut(part reusePart) {
	for at, frame := range s.frames {
		switch {
		case part.state:
			frame.hover, frame.focus, frame.active = "", "", ""
		case part.patch > 0:
			if idx := part.patch - at*16 - 1; idx >= 0 && idx < len(frame.patches) {
				frame.patches = slices.Delete(frame.patches, idx, idx+1)
			}
		case part.unwrap:
			frame.root.unwrap(part.key)
		case part.class == "" && part.attr == "" && !part.text:
			frame.root.drop(part.key)
		default:
			frame.root.walk(nil, func(node, _ *reuseDocNode) {
				if node.key != part.key {
					return
				}

				if part.text {
					node.text = node.text[:1]
				}

				node.classes = slices.DeleteFunc(node.classes, func(class string) bool { return class == part.class })
				node.attrs = slices.DeleteFunc(node.attrs, func(attr [2]string) bool { return attr[0] == part.attr })
			})
		}
	}
}
