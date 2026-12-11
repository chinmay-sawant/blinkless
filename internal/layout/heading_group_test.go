package layout

import (
	"math/rand/v2"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// referenceHeadingGroupEnd is the forward scan headingGroupEnds replaced. It
// is quadratic in a run of headings, and kept here as the specification.
func referenceHeadingGroupEnd(siblings []*box, headingIdx int) float64 {
	heading := siblings[headingIdx]
	end := heading.y + heading.height

	for next := headingIdx + 1; next < len(siblings); next++ {
		block := siblings[next]
		if block.opStart > block.opEnd {
			continue
		}

		if blockBottom := block.y + block.height; blockBottom > end {
			end = blockBottom
		}

		if isHeadingBox(block) || referenceNextOpensHeading(siblings, next+1) {
			continue
		}

		break
	}

	return end
}

func referenceNextOpensHeading(siblings []*box, from int) bool {
	for idx := from; idx < len(siblings); idx++ {
		if siblings[idx].opStart > siblings[idx].opEnd {
			continue
		}

		return isHeadingBox(siblings[idx])
	}

	return false
}

// TestHeadingGroupEndsMatchesForwardScan compares the backward pass with the
// forward scan on random sibling lists: headings, content blocks, and boxes
// without operations in any order, with random heights.
func TestHeadingGroupEndsMatchesForwardScan(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // fixed seed: a reproducible test fixture, not a secret
	names := []string{"h1", "h2", "h3", "p", "div", "p"}

	for round := range 3000 {
		count := 1 + rng.IntN(12)
		siblings := make([]*box, count)
		y := 0.0

		for i := range siblings {
			height := float64(rng.IntN(40))
			item := &box{node: &html.Node{Name: names[rng.IntN(len(names))]}, y: y, height: height, opStart: 0, opEnd: 1}

			if rng.IntN(5) == 0 {
				item.opStart, item.opEnd = 3, 2 // no operations
			}

			siblings[i] = item
			y += height
		}

		ends := headingGroupEnds(siblings)

		for idx, item := range siblings {
			if !isHeadingBox(item) || item.opStart > item.opEnd {
				continue
			}

			if want := referenceHeadingGroupEnd(siblings, idx); ends[idx] != want {
				t.Fatalf("round %d heading %d: end = %v, want %v", round, idx, ends[idx], want)
			}
		}
	}
}

// TestHeadingGroupEndsLongRunIsLinear builds a long run of consecutive headings
// and checks the table is built without a per-heading scan.
func TestHeadingGroupEndsLongRunIsLinear(t *testing.T) {
	t.Parallel()

	const count = 200000

	siblings := make([]*box, count)
	for i := range siblings {
		siblings[i] = &box{node: &html.Node{Name: "h2"}, y: float64(i), height: 1, opStart: 0, opEnd: 1}
	}

	ends := headingGroupEnds(siblings)
	if ends[0] != float64(count) {
		t.Fatalf("first heading group ends at %v, want %d", ends[0], count)
	}
}

// TestAddHeadingKeepsNoHeadingsAllocatesNothing guards the early return: a box
// whose children are not headings must not build the group tables, because
// that ran once per box on every layout.
func TestAddHeadingKeepsNoHeadingsAllocatesNothing(t *testing.T) {
	children := make([]*box, 20)
	for i := range children {
		children[i] = &box{node: &html.Node{Name: "div"}, y: float64(i), height: 1, opStart: 0, opEnd: 1}
	}

	parent := &box{children: children}
	collector := &breakCollector{}

	if got := testing.AllocsPerRun(100, func() { collector.addHeadingKeeps(parent) }); got != 0 {
		t.Fatalf("addHeadingKeeps without headings allocated %v times, want 0", got)
	}

	if len(collector.keep) != 0 {
		t.Fatalf("keep = %v, want none", collector.keep)
	}
}

// TestAddHeadingKeepsStillKeepsHeadingGroups checks the early return does not
// skip a box that does have a heading.
func TestAddHeadingKeepsStillKeepsHeadingGroups(t *testing.T) {
	t.Parallel()

	children := []*box{
		{node: &html.Node{Name: "h2"}, y: 0, height: 10, opStart: 0, opEnd: 1},
		{node: &html.Node{Name: "p"}, y: 10, height: 30, opStart: 0, opEnd: 1},
	}
	collector := &breakCollector{}
	collector.addHeadingKeeps(&box{children: children})

	if len(collector.keep) != 1 || collector.keep[0] != [2]float64{0, 40} {
		t.Fatalf("keep = %v, want [[0 40]]", collector.keep)
	}
}
