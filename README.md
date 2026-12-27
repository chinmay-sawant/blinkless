<p align="center">
  <img src="assets/01-flat-cartoon.png" alt="Blue Blinkless gopher arranging page content" width="160">
</p>

<h1 align="center">blinkless</h1>

blinkless is a layout engine for HTML and CSS. Both are inputs. HTML alone is not enough: the tree has no placement until the stylesheets are applied.

`html.Parse` reads the document. `css.Apply` applies its `<style>` blocks and any extra sheets you pass. `layout.DisplayList` places that styled document and returns a drawing list. The list is the output.

A browser engine such as Blink does this too, and then it keeps going. It runs script and it paints pixels. This engine does not run script. The drawing list is where the layout stops.

`v0.2.4` is the current release (minimum Go `1.26.12`), a patch fixing CSS grid, flex, table, SVG, `opacity: 0`, font fallback, and relayout issues, adding `layout.StickyViewInto` and `data-bl-viewport-top`, and improving style-matching, sticky-scroll, and batched-patch performance. `v0.2.3` added `HostRoundedBackgrounds`, `DisplayOp.ImageDigest()`, `pre` blank-run and flex `max-width` fixes, and cheaper rounded backgrounds. `v0.2.2` added full WOFF2 `@font-face` support (including CFF/OTTO outlines, `data:` URLs, `http(s)` sources, `FontPaths`, and `css.DecodeWOFF2`), CSS `::before`/`::after` real boxes, UAX #9 Unicode bidirectional text reordering (with `golang.org/x/text` as the third direct module alongside `go-text/typesetting` and `tdewolff/canvas`), CSS footnotes, upright vertical/CJK text with `vert` glyph forms and `sideways-rl`/`sideways-lr`, multi-column fragmentation and overflow, Chrome-aligned table defaults and margin collapsing, stylesheet URL resolution and `var()` URL hardening, and painter options (`css.Options.Log`, `layout.Options.HostFilters`, `InsideBorders`, `KeepProjection`, plus `SkipBoxes` and `PaginationVisitor` from `v0.2.1`). The CSS catalog holds 785 implemented rows (0 partial, 0 unsupported, 0 intentionally ignored). The site reads its displayed release from `ENGINE_STATS.version` (`frontend/src/data/properties.ts:9`). The output remains `layout.DisplayList`.

The `v0.0.2` resource limits still apply: a stylesheet over 32 MiB is rejected, element nesting stops at 1024, `html.Parse` rejects a source over 64 MiB (`html.ParseWithLimit` takes another bound), and SVG `text`, `tspan`, and `textPath` are removed before an SVG image is rasterized.

Each entry is one drawing operation: a filled or stroked rectangle, a line, a text run, an image, a link target, a list marker, or collapsed table border segments. A deactivated operation and a group boundary carry no paint. Operation coordinates are canvas points, y down. Text Y is the baseline. Element boxes on the same result are CSS pixels, y down, origin at the top left.

```text
HTML + CSS -> parse -> style -> layout -> drawing list
```

```go
tree, err := html.Parse([]byte("<h1>Hello</h1>"))
styled, err := css.Apply(ctx, tree, css.Options{WidthPx: 800, HeightPx: 600})
display, err := layout.DisplayList(ctx, styled)

for _, index := range display.Order {
    op := display.Ops[index]
    // draw op on your own canvas
}
```

`display.Order` is paint order. `display.Ops` is source order.

The module path is `github.com/chinmay-sawant/blinkless`. The root package clause is `package blinkless`. The layout call is `github.com/chinmay-sawant/blinkless/layout`.
