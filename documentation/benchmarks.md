# Benchmarks

## Comparison with Lightning CSS (parse only)

Lightning CSS is a Rust CSS parser and minifier. blinkless is a layout engine,
and its CSS front end is `css.Parse` (`css/css.go:130`). The only like-for-like
test is parsing, so that is all this section measures. blinkless has no
minifier, so Lightning CSS's `transform` benchmark has no counterpart here.

**How the numbers were taken** (one machine, 13th-gen i7-13700HX, 24 threads,
Go 1.26, Rust 1.96, December 2026):

- Both engines parsed the same bytes. Four files are the generated fixtures from
  Lightning CSS's `benches/common/mod.rs`, dumped to disk. Two are real files:
  Bootstrap 4.6.2 `bootstrap.css` and animate.css 4.1.1.
- Lightning CSS (commit `29e346f`) ran its own `stylesheet/parse` Criterion
  bench for the four generated files. The two real files came from a small
  probe that parses in a loop.
- blinkless ran a Go port of the same bench (median of 5 runs), plus the same
  probe.
- Memory came from a fresh process per file. Rust used a counting allocator.
  Go used `runtime.MemStats`. RSS growth is peak RSS after the run minus RSS
  before it.
- The harness is `tools/benchmarks` (see its README). `lightningcss/run.sh`
  reruns the whole comparison. These numbers are one machine on one day, so
  treat them as a rough guide and not a promise.
- Third-party inputs (Bootstrap 4.6.2, animate.css 4.1.1) are MIT and live in
  `tools/benchmarks/assets/` with their licenses. Lightning CSS is MPL-2.0, so
  none of its source or fixtures is committed; `run.sh` fetches it into the
  git-ignored `tools/benchmarks/.work/`.

### Speed per parse (first measurement, before the speedups below)

The multiplier is Lightning CSS time divided by blinkless time. Above 1x means
blinkless is faster.

| Fixture | Lightning CSS | blinkless | Multiplier |
|---|---|---|---|
| small (542 B) | 9.35 µs | 3.87 µs | 2.42x faster |
| medium (65 KB) | 1.08 ms | 0.84 ms | 1.30x faster |
| large (260 KB) | 5.50 ms | 3.46 ms | 1.59x faster |
| conditional-run (102 KB) | 1.52 ms | 1.08 ms | 1.41x faster |
| bootstrap-4.css (200 KB) | 2.47 ms | 3.64 ms | 1.47x slower (fixed below) |
| animate.css (95 KB) | 0.90 ms | 0.89 ms | 1.01x (tie) |

### Memory per parse (first measurement, before the speedups below)

For bytes allocated the multiplier is Lightning CSS divided by blinkless. For
allocation count and RSS growth it is blinkless divided by Lightning CSS.

| Fixture | Bytes allocated (LCSS / blinkless) | Multiplier |
|---|---|---|
| small | 25.7 KB / 3.4 KB | blinkless 7.66x less |
| medium | 1.73 MB / 749 KB | blinkless 2.30x less |
| large | 6.90 MB / 3.22 MB | blinkless 2.14x less |
| conditional-run | 2.70 MB / 816 KB | blinkless 3.31x less |
| bootstrap-4 | 5.07 MB / 3.01 MB | blinkless 1.69x less |
| animate | 1.32 MB / 742 KB | blinkless 1.77x less |

| Fixture | Allocations (LCSS / blinkless) | Multiplier |
|---|---|---|
| small | 38 / 34 | blinkless 1.1x fewer |
| medium | 2,912 / 7,828 | blinkless 2.69x more |
| large | 11,556 / 31,898 | blinkless 2.76x more |
| conditional-run | 5,387 / 10,755 | blinkless 2.00x more |
| bootstrap-4 | 8,473 / 32,293 | blinkless 3.81x more |
| animate | 3,382 / 4,926 | blinkless 1.46x more |

| Fixture | RSS growth (LCSS / blinkless) | Multiplier |
|---|---|---|
| small | 1.5 / 6.1 MB | blinkless 3.97x more |
| medium | 2.7 / 6.9 MB | blinkless 2.55x more |
| large | 6.8 / 9.9 MB | blinkless 1.46x more |
| conditional-run | 3.7 / 6.8 MB | blinkless 1.85x more |
| bootstrap-4 | 5.6 / 9.5 MB | blinkless 1.71x more |
| animate | 2.5 / 6.7 MB | blinkless 2.70x more |

An idle Rust probe sits near 2 MB of RSS. The Go test binary sits near 14 MB,
because of the Go runtime. Go also keeps garbage until a collection runs.

### CSS property support

| | Lightning CSS | blinkless | Multiplier |
|---|---|---|---|
| Properties | 351 | 778 | blinkless 2.2x more |
| In both | 319 | 319 | |
| Only in one | 32 | 497 | |

Of the 319 shared names, 290 are draft-spec, 18 SVG, 8 browser-UI, 2 aliases
and 1 vendor property. The 351 come from `define_properties!` in Lightning
CSS's `src/properties/mod.rs`. The 778 are the `implemented` rows in
`testdata/css/catalog/properties.json`, plus 38 aliases and 7 intentionally
ignored rows.

The two counts do not measure the same thing. blinkless counts a property when
the layout engine acts on it. Lightning CSS counts a property it parses into a
typed value that it can minify and prefix. Lightning CSS still passes unknown
properties through untouched.

### Why blinkless was slower on bootstrap-4 (profile of the first measurement)

Bootstrap 4 is mostly selectors: long descendant chains, many classes and
pseudo-classes per rule. blinkless parses every selector into a structure while
it reads the file, and the profile shows that is where the time goes.

CPU profile (about 5 ms per parse, 906 runs):

- `parseSelectorListCapped` takes 41% of the time, and `parseSelectorCtx`
  inside it 34%.
- `runtime.growslice` takes 22%, so slices growing one step at a time cost more
  than the parsing logic around them.
- Garbage collection takes about 15%.
- `splitTopLevelCapped` (comma splitting) takes 12% on its own.

Allocation profile (629,000 objects across 20 parses): selector parsing makes
71% of them. The biggest single sites are:

| Site | Share of allocations | What it does |
|---|---|---|
| `internal/css/selector_parser.go:54` | 20% | `cur.WriteByte` adds one byte at a time to a `strings.Builder` that starts empty |
| `splitTopLevelCapped` | 15% | builds the comma-split pieces of a selector list |
| `selector_parser.go` flush closure in `splitSelectorChain` | 14% | copies each finished token into a new string |
| `selector_parser.go:270` | 13% | `part.Classes = append(...)` starts from a nil slice for every compound |
| `selector_parser.go:118` | 25% of bytes | `sel.Parts = append(...)` grows a slice per selector |

animate.css is mostly keyframes with few selectors, which is why blinkless tied
Lightning CSS there and lost on bootstrap. The fixes that followed are listed
below, with the results.

### What changed after the profile

All edits are in `internal/css`:

| Change | Where |
|---|---|
| Pass `SelectorPart` (136 bytes) by pointer through the compound helpers instead of copying it in and out of every call | `selector_parser.go` (`parseCompound*`, `append*Pseudo`) |
| Record a selector token as a range into the selector text, and fall back to a byte buffer only for escapes and the added `*` prefix, so verbatim tokens cost no allocation and no copy | `selector_parser.go` (`tokenBuf`) |
| Keep the token list in a stack array in the caller | `has.go` (`parseSelectorCtx`), `selector_parser.go` (`splitSelectorChainInto`) |
| Size `sel.Parts` once from the compound count; size the split result once from a separator count | `has.go`, `css.go` (`splitTopLevelCapped`) |
| Skip the comma split for a selector list that has no comma | `css.go` (`parseSelectorListCapped`) |
| Remove a second specificity pass over every parsed selector | `css.go` (`parseSelectorListCapped`) |
| Skip plain text with a 256-entry byte table instead of a `switch` per byte | `css.go` (`splitTopLevelCapped`, `takeBlock`, `findBlock`, `stripComments`) |

Bootstrap 4.6.2, median of 5 runs of `BenchmarkParse`, same machine, taken one
change at a time while working. These runs were not back to back with master,
so use the A/B table further down for the headline:

| Step | Time per parse | Allocations |
|---|---|---|
| Start | 3.97 ms | 32,293 |
| Token buffer, pre-sized slices | 3.57 ms | 28,633 |
| Parts by pointer | 3.37 ms | 28,633 |
| Table split, no duplicate specificity | 3.25 ms | 28,633 |
| Token slices instead of copies | 3.13 ms | 24,596 |
| Byte-table block scanners | 2.87 ms | 24,596 |
| Range-based tokens, stack token list, no split for one selector | 2.43 ms | 16,611 |

Keeping the token buffer on the stack did not help (it still escaped to the
heap), so that edit was dropped.

### Old versus new, back to back

The master parser and this branch, same harness and same bytes, alternated
twice with 4 runs each (8 samples per fixture, median shown):

| Fixture | Old (master) | New | Improvement | Allocations old / new |
|---|---|---|---|---|
| small | 3.8 µs | 2.9 µs | 1.34x (25% faster) | 34 / 24 (29% fewer) |
| medium | 816 µs | 646 µs | 1.26x (21%) | 7,828 / 4,943 (37% fewer) |
| large | 3.47 ms | 2.60 ms | 1.33x (25%) | 31,898 / 19,637 (38% fewer) |
| conditional-run | 1.07 ms | 0.85 ms | 1.25x (20%) | 10,755 / 6,925 (36% fewer) |
| bootstrap-4.6.2 | 3.51 ms | 2.51 ms | 1.40x (29%) | 32,293 / 16,610 (49% fewer) |
| animate-4.1.1 | 884 µs | 650 µs | 1.36x (26%) | 4,926 / 4,242 (14% fewer) |

### Current results against Lightning CSS

Same method as the first measurement, from one `lightningcss/run.sh` run. Time
is the loop average per parse. The multiplier is Lightning CSS divided by
blinkless for time and bytes, and blinkless divided by Lightning CSS for
allocation count.

| Fixture | Time (LCSS / blinkless) | Multiplier | Bytes (LCSS / blinkless) | Multiplier | Allocations (LCSS / blinkless) | Multiplier |
|---|---|---|---|---|---|---|
| small | 9.14 µs / 2.84 µs | 3.21x faster | 25.7 KB / 2.9 KB | 8.8x less | 38 / 24 | 1.6x fewer |
| medium | 1.09 ms / 0.60 ms | 1.81x faster | 1.73 MB / 654 KB | 2.64x less | 2,912 / 4,943 | 1.70x more |
| large | 4.46 ms / 2.53 ms | 1.77x faster | 6.90 MB / 2.83 MB | 2.44x less | 11,556 / 19,638 | 1.70x more |
| conditional-run | 1.63 ms / 0.86 ms | 1.91x faster | 2.70 MB / 725 KB | 3.73x less | 5,387 / 6,925 | 1.29x more |
| bootstrap-4.6.2 | 2.51 ms / 2.39 ms | 1.05x faster | 5.07 MB / 2.47 MB | 2.05x less | 8,473 / 16,611 | 1.96x more |
| animate-4.1.1 | 0.92 ms / 0.63 ms | 1.47x faster | 1.32 MB / 714 KB | 1.84x less | 3,382 / 4,242 | 1.25x more |

blinkless is now ahead of Lightning CSS on every fixture, but only by about 5%
on Bootstrap, which is within run-to-run noise (Lightning CSS measured 2.47 to
2.60 ms across runs). Read it as level. It still makes about twice as many
allocations on Bootstrap: one `Classes` slice per class and one `Parts` slice
per selector.

### Did the speedups change what the parser produces?

Checks, old parser against new parser, rerun on the final code:

- **Parse output:** every `.css` file and every `<style>` block in every HTML
  file in the repo (948 sources, including the Lightning CSS test files) was
  parsed by both, and the full structure was dumped field by field. The
  dumps are byte-identical (6.8 MB).
- **Adversarial selectors:** 6,041 selectors, each parsed on its own, covering
  escapes, bare attribute selectors at the start of a compound, descendant and
  other combinators, pseudo-classes and pseudo-elements, unbalanced brackets
  and parentheses, and random fragments. 4,424 parse, 1,617 are rejected, and
  both parsers agree on every one (2.2 MB of dumped structure, identical).
- **Rendered pixels, golden fixtures:** the sibling `gowkhtmltopdf` image
  generator was built twice, once against the master blinkless and once
  against this branch, and rendered all 70 golden fixtures to PNG. 67 are
  byte-identical at full size. Three (`fixture-56-architecture-diagram`,
  `fixture-60-implemented-props-a`, `font-examples`) exceed the generator's
  size budget at full size in both builds, so they were rendered at zoom 0.5
  and 0.25 instead; every render that succeeds is byte-identical, and the one
  that fails (`fixture-56` at 0.5) fails the same way in both.
- **Rendered pixels, property sheets:** the 50 CSS property demo sheets
  (`gowkhtmltopdf/testdata/properties/html`, rendered with the command in that
  folder's README: `--font-path testdata/fonts/implemented-audit --width 794`)
  are byte-identical between old and new, and byte-identical to the PNGs
  already committed in `gowkhtmltopdf/testdata/properties/img` (50 of 50), so
  regenerating them changes nothing.
- **Fuzzing:** `FuzzParseCSS` and `FuzzMatchSelector`, 45 seconds each on the
  final code (about 1.9 million executions), no failure.

These checks are one-off runs against scratch copies. They are not part of
`make test`.
