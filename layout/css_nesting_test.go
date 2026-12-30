package layout_test

import (
	"fmt"
	"strings"
	"testing"
)

// nestingPaint writes the drawing list of a page as text.
func nestingPaint(t *testing.T, source string) string {
	t.Helper()

	var out strings.Builder

	display := displayOf(t, source)
	for index := range display.Ops {
		op := &display.Ops[index]
		fmt.Fprintf(&out, "%d %q %.2f,%.2f %.2fx%.2f rgb %.2f,%.2f,%.2f\n",
			op.Kind, op.Text, op.X, op.Y, op.W, op.H, op.R, op.G, op.B)
	}

	return out.String()
}

// TestNestedRulesPaintLikePlainOnes lays out a sheet with nested rules and the
// same sheet written without nesting.
func TestNestedRulesPaintLikePlainOnes(t *testing.T) {
	t.Parallel()

	const body = `<div class="card"><h2>Title</h2><div class="row"><p>A</p><p class="on">B</p></div></div>
		<div class="card wide"><h2>Next</h2></div>`

	const nested = `<!DOCTYPE html><style>
		.card { container-type: inline-size; color: #a00; padding: 4px;
			&.wide { padding: 12px }
			& + & { margin-top: 9px }
			h2, .row { margin: 3px; &::before { content: "- "; color: #0a0 } }
			.row { display: flex; gap: 5px;
				> p { padding: 2px; &.on { background: #ff0 } }
				@container (min-width: 50px) { gap: 25px; p { color: #00a } }
			}
			@media (min-width: 100px) { background: #eee; @supports (display: flex) { border: 1px solid #0aa } }
			@media (min-width: 9000px) { display: none }
			padding-left: 7px;
		}</style>`

	const plain = `<!DOCTYPE html><style>
		.card { container-type: inline-size; color: #a00; padding: 4px }
		.card.wide { padding: 12px }
		.card + .card { margin-top: 9px }
		.card h2, .card .row { margin: 3px }
		.card h2::before, .card .row::before { content: "- "; color: #0a0 }
		.card .row { display: flex; gap: 5px }
		.card .row > p { padding: 2px }
		.card .row > p.on { background: #ff0 }
		@container (min-width: 50px) { .card .row { gap: 25px } .card .row p { color: #00a } }
		@media (min-width: 100px) { .card { background: #eee; border: 1px solid #0aa } }
		.card { padding-left: 7px }</style>`

	if got, want := nestingPaint(t, nested+body), nestingPaint(t, plain+body); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
