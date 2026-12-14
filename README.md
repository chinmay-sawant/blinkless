<p align="center">
  <img src="assets/01-flat-cartoon.png" alt="Blue Blinkless gopher arranging page content" width="160">
</p>

<h1 align="center">blinkless</h1>

blinkless is a layout engine for HTML and CSS. Both are inputs. HTML alone is not enough: the tree has no placement until the stylesheets are applied.

`html.Parse` reads the document. `css.Apply` applies its `<style>` blocks and any extra sheets you pass. `layout.DisplayList` places that styled document and returns a drawing list. The list is the output.

A browser engine such as Blink does this too, and then it keeps going. It runs script and it paints pixels. This engine does not run script. The drawing list is where the layout stops.

`v0.2.0` is the current release (minimum Go `1.26.12`). It adds opt-in pagination exports for PDF backends (`layout.Options.IncludePagination`, `Display.Pagination`, `Display.AnchorVisible`, `html.Document.Title`/`Lang`, `css.Document.PageRules`), public host options (`css.Options.BaseURL`/`Fetch`/`FontPaths`/`RestrictNetwork`, `layout.Options.Zoom`/`NoBackground`), spring-motion APIs (`Box.Margin`/`Padding`, `layout.RelayoutElementsWithOverrides`, `Op.SetTextFillTint`/`TextFillTint`), hostile-input hardening (including blocking `file:` subresources from `http(s)` bases and dropping the loader cookie jar), and allocation fixes. The CSS catalog holds 777 implemented rows (`scripts/css-catalog-map.py:781-784`). The site reads its displayed release from `ENGINE_STATS.version` (`frontend/src/data/properties.ts:9`). The output remains `layout.DisplayList`.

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
