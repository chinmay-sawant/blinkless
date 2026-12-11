package css

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkScaleParseRules parses sheets of 1k, 10k and 100k rules. Each
// size should cost about ten times the one before; a larger step is a
// quadratic path in the parser or the rule-count check.
func BenchmarkScaleParseRules(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		var src strings.Builder

		for i := range n {
			fmt.Fprintf(&src, ".c%d > p:nth-child(2n+1) { margin: %dpx; color: #%06x }\n", i, i%40, i)
		}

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

// BenchmarkScaleParseNested parses the same rules inside one @media and one
// @supports block, which takes the nested rule-list path.
func BenchmarkScaleParseNested(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		var src strings.Builder

		src.WriteString("@media screen { @supports (display:grid) {\n")

		for i := range n {
			fmt.Fprintf(&src, ".c%d { margin: %dpx }\n", i, i%40)
		}

		src.WriteString("} }\n")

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
