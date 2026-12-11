package html

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkScaleParseSiblings parses a flat list of 1k, 10k and 100k items.
func BenchmarkScaleParseSiblings(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		var src strings.Builder

		src.WriteString("<ul>")

		for i := range n {
			fmt.Fprintf(&src, `<li class="row r%d" data-i="%d">item %d</li>`, i%7, i, i)
		}

		src.WriteString("</ul>")

		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(src.Len()))

			for range b.N {
				if _, err := Parse(src.String()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkScaleParseNesting parses nested divs 100, 400 and 1600 deep.
func BenchmarkScaleParseNesting(b *testing.B) {
	for _, n := range []int{100, 400, 1_600} {
		src := strings.Repeat("<div>", n) + "x" + strings.Repeat("</div>", n)

		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()

			for range b.N {
				if _, err := Parse(src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkScaleParseMisnested parses unclosed formatting elements, the input
// that drives the adoption-agency steps: 100, 400 and 1600 <b> or <i> tags
// opened and never closed, with block content between them.
func BenchmarkScaleParseMisnested(b *testing.B) {
	for _, n := range []int{100, 400, 1_600} {
		var src strings.Builder

		for i := range n {
			if i%2 == 0 {
				src.WriteString("<b>")
			} else {
				src.WriteString("<i>")
			}

			src.WriteString("<p>x")
		}

		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()

			for range b.N {
				if _, err := Parse(src.String()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
