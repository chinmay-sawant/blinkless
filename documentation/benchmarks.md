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

### Speed per parse

The multiplier is Lightning CSS time divided by blinkless time. Above 1x means
blinkless is faster.

| Fixture | Lightning CSS | blinkless | Multiplier |
|---|---|---|---|
| small (542 B) | 9.35 µs | 3.87 µs | 2.42x faster |
| medium (65 KB) | 1.08 ms | 0.84 ms | 1.30x faster |
| large (260 KB) | 5.50 ms | 3.46 ms | 1.59x faster |
| conditional-run (102 KB) | 1.52 ms | 1.08 ms | 1.41x faster |
| bootstrap-4.css (200 KB) | 2.47 ms | 3.64 ms | 1.47x slower |
| animate.css (95 KB) | 0.90 ms | 0.89 ms | 1.01x (tie) |

### Memory per parse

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

### Why blinkless is slower on bootstrap-4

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

animate.css is mostly keyframes with few selectors, which is why blinkless ties
Lightning CSS there and loses on bootstrap. The cheap fixes are to pre-size the
builder and the two slices, and to split selectors without copying. No fix has
been made or measured yet, so the size of the gain is unknown.

### What changed after the profile

Three small edits, all in `internal/css`:

| Change | Where |
|---|---|
| Reuse one byte buffer for selector tokens instead of a `strings.Builder` that was reset (and regrown byte by byte) for every token | `selector_parser.go` (`tokenBuf`, `splitSelectorChain`) |
| Size `sel.Parts` once from the compound count | `has.go` (`parseSelectorCtx`) |
| Size the split result once from a separator count | `css.go` (`splitTopLevelCapped`) |

Bootstrap 4.6.2, same machine, same method (median of 5 for blinkless):

| Measure | Before | After | Change |
|---|---|---|---|
| Time per parse | 3.97 ms | 3.57 ms | 10% faster |
| Allocations | 32,293 | 28,633 | 11% fewer |
| Bytes allocated | 3.01 MB | 2.91 MB | 3% fewer |
| Versus Lightning CSS (2.47 to 2.60 ms) | 1.47x slower | 1.35x slower | gap narrowed |

blinkless is still slower on this file. What is left is mostly one string copy
per selector token, one `Classes` slice per class, and the `[]string` token list
that `splitSelectorChain` returns. Removing those means parsing selectors
without the intermediate token list, which is a larger change than this pass.
Trying to keep the token buffer on the stack did not help (it still escaped to
the heap), so that edit was dropped.
