# Go library API

Module path: `github.com/chinmay-sawant/blinkless`.

The root package is the module anchor. The calls live in `html`, `css`, and `layout`.

## Drawing list

| Package | Call | Result |
|---------|------|--------|
| `html` | `Parse` | An HTML tree |
| `css` | `Parse`, `Apply` | Stylesheets applied to that tree |
| `layout` | `DisplayList` | Boxes and drawing operations |

`css.Apply` needs `WidthPx` and `HeightPx` greater than zero. Pass linked CSS through the HTML `<style>` block or `css.Options.Extra`.

An image on the list keeps its encoded bytes. Orientation or a clip that cannot stay in those bytes re-encodes that one operation as a PNG. That is the bitmap fallback.

### Document metadata, host options, and print exports

- **`html.Document` metadata (`html/parse.go:104-148`).** `Document.Title()` returns the text content of the first `<title>` element (`""` when absent). `Document.Lang()` returns the `lang` (or `xml:lang`) attribute on the document root or `<html>` element (`""` when unset).
- **`css.Options`, `@page` rules, and WOFF2 (`css/css.go:89-138`, `css/page.go:5-24`, `css/woff2.go:9`).** Beyond `WidthPx`, `HeightPx`, `Media`, `Extra`, and `Focus`/`Hover`/`Active`, `css.Options` accepts:
  - `ViewportWidthPt`, `ViewportHeightPt`: exact viewport dimensions in points (override `px * 0.75` for non-integer paper sizes such as A4).
  - `BaseURL`: resolves relative `<link>`, `@import`, and `@font-face` references (empty uses `"inline"`). A `url()` written in a linked or imported sheet resolves against that sheet, including image addresses passed to `layout.Options.Images`; one held in a custom property resolves against the sheet that uses `var()`, as in browsers.
  - `Fetch`: custom `func(ctx context.Context, rawURL string) ([]byte, error)` replacing the built-in loader.
  - `FontPaths`: directories or individual `.ttf`/`.otf`/`.woff2` files indexed into the base font registry before `@font-face` merge.
  - `RestrictNetwork`: refuses loopback, private, link-local, and metadata destinations and blocks cross-host redirects.
  - `Log`: optional `io.Writer` that receives one warning line for each stylesheet or `@font-face` source that was refused or failed to load or decode (nil discards). `Relayout` reuses it when it has to collect again.
  - `PageBoxViewport`: callback resolving inline `@page` rules (`[]PageRule`) into printable content box points before evaluating `<link media>` and `@import` media queries.
  - All options carry across `css.Document.Relayout`. `css.Document.PageRules()` returns all collected `@page` rules (`PageRule`, `PageStyle`, `PageMarginBoxes`) in cascade order.
  - `css.DecodeWOFF2(data []byte) ([]byte, error)` decodes a WOFF2 font stream (TrueType or CFF/OTTO outlines) into TrueType SFNT bytes.
- **`layout.Options` (`layout/layout.go:178-255`).** Beyond `Images`, `RetainState`, and `CullWindow`, `layout.Options` accepts:
  - `Zoom`: uniform CSS length scale factor (0 keeps default 1 with print width fitting; positive locks layout to that factor; negative, NaN, or Inf returns an error).
  - `NoBackground`: suppresses background color and background image paint operations when true.
  - `NormalLineHeightRatio`: resolves `line-height: normal` to `ratio * font-size` when positive instead of face `hhea` metrics.
  - `IncludePagination`: populates `Display.Pagination` (`*PaginationMeta`, containing `Boxes []PrintBox`, `Count int`, `RootColorScheme`, `RootColorAdjust`) and `Display.AnchorVisible` (`[]AnchorVisiblePair`) for paginating PDF backends. `PrintBox` exposes `IsThead`, `IsTfoot`, `RepaintBackground`, `BorderRight`, and `WritingMode`. Off by default so image-only callers pay zero extra allocation.
  - `SkipBoxes`: skips building `Display.Boxes` when `RetainState` is false, cutting memory for hosts that read only `Ops` and pagination data.
  - `PaginationVisitor`: streams each `PrintBox` to a callback using one scratch struct instead of allocating `Pagination.Boxes` (recorded count is in `PaginationMeta.Count`).
  - `HostFilters`: skips baking CSS filter effects onto images when the host filters layer groups itself.
  - `InsideBorders`: paints stroked borders inside the border box (insetting radii) so raster painters render crisp 1px borders.
  - `KeepProjection`: keeps 3D projection data on all operations in paginated output instead of flattening.
- **`layout.Box` spacing, upright helpers, and `DisplayOp` helpers (`layout/layout.go:62-68`, `layout/displaylist.go:53-135`, `layout/upright.go:16-37`).**
  - `Box.Margin` and `Box.Padding` report computed spacing as `[4]float64` in CSS pixels (`top, right, bottom, left`; `auto` margins read as `0`).
  - `DisplayOp.ZIndex` is `int32` (narrowed from `int` in `v0.2.0`). `Display.Width` and `Display.Height` clamp to `math.MaxInt32` on oversize canvases.
  - `DisplayOp.SetTextFillTint(r, g, b, mix)` and `DisplayOp.TextFillTint()` let a host tint a gradient or image text fill (`TextFillImage`) without copying shared image bytes. `DisplayOp.TextFlatAlpha()` returns the flat text color alpha painted under a gradient or image fill.
  - `DisplayOp.UprightText()`, `DisplayOp.FootnoteCall()`, `DisplayOp.IsCanvasFill()`, and `DisplayOp.MarkerShape()` expose upright vertical runs, CSS footnote call markers, root canvas-propagating fills, and vector shapes for `disc`/`circle`/`square` list markers. `DisplayOp.ShapedText()` also shapes strong right-to-left (Hebrew and Arabic) runs when `FontFeatures` and `TextLanguage` are empty.
  - `layout.UprightGlyph`, `layout.UprightGlyphs`, `layout.UprightCells`, and `(*Display).ExpandUprightText()` place or expand upright vertical text runs into per-glyph horizontal operations.
  - `DisplayWordSpacing(op)` returns extra advance after each space on a text run; `BgFixedInfo` carries `background-attachment: fixed` expansion data (`BgFixedValue`).

## Patching one element

A host that keeps a laid out page can edit one element and ask the engine to
re-place that element only. The tree edit goes through `html`, the re-layout
goes through `layout`.

The patch needs the layout state the placement produced, so the host asks for
it when it lays the page out: `layout.Options.RetainState`. A display laid out
without it carries no layout state, and `RelayoutElement` refuses it with
`layout.ErrNoRetainedState`. A host that never patches an element leaves the
option off and keeps the cheaper display.

```go
tree, _ := html.Parse(source)
styled, _ := css.Apply(ctx, tree, css.Options{WidthPx: 800, HeightPx: 600})
page, _ := layout.DisplayListOptions(ctx, styled, layout.Options{RetainState: true})

// later, on a click
tree.SetAttribute("card", "class", "card selected")

patch, err := layout.RelayoutElement(ctx, styled, page, "card", layout.Options{})
```

The retained state is the resolved styles of the document and the box tree the
placement produced. It is not free, so a host that only draws the page should
leave the option off. The measured live heap one laid-out page keeps alive,
from `BenchmarkDisplayRetainedBytes` in `layout/displaylist_retain_test.go`:

| Elements in the page | Retention off | Retention on | The retained state costs |
|----------------------|---------------|--------------|--------------------------|
| 31 | 34 KB | 201 KB | 167 KB |
| 283 | 302 KB | 579 KB | 277 KB |
| 703 | 744 KB | 1198 KB | 454 KB |

Run it with `go test ./layout -run '^$' -bench BenchmarkDisplayRetainedBytes
-benchtime=5x`. The measurement reads the process heap, so run it alone.

Most of the retained state is the resolved styles and the box tree. The style
store keeps the distinct styles of a page in backing arrays (growing from eight
records to sixty-four) with lazily shared style groups so a page with a few
distinct styles keeps a small footprint. The rest of the retained state is the
box tree, about 420 bytes per element.

`layout.RelayoutElementsWithOverrides(ctx, doc, prev, overrides, options)`
(`layout/relayout_element.go:296`) applies layout property overrides for
several elements in one pass and lays out each affected containing block once,
so siblings in the same block keep all of their overridden sizes. Every
`Override` must set `ElementID`. Targets and values are validated before the
first block is built; if a build-time failure (`ErrOverrideReflow`) occurs
after an earlier block was already patched, it returns the patched display
together with an error wrapping `layout.ErrPartialRelayout`.

The scale benchmark and the batch element relayout API are landed.
`layout/invoice_scale_bench_test.go` records layout cost on a
deterministic 1000-row invoice page, and `layout.RelayoutElements`
re-places several element subtrees in one call for hosts that edit more
than one element at a time. Figures are TBD pending the benchmark run;
the retained-bytes table above stays the committed reference until then.

`layout.RelayoutElements(ctx, doc, prev, elementIDs, options)` returns the
whole patched display. It threads the ids over one private clone of the
retained placement and builds one display, so a batch pays one display
build instead of one per id. An empty id list returns `prev`. A missing id
returns `layout.ErrNoElement`; any refused or missing id aborts the whole
batch and leaves `prev` untouched. Adopt the returned display only on a nil
error. The ids run sequentially; each splice feeds the next.

An id whose only change is the background color of a box the placement
already holds skips layout. The batch resolves the new styles for the
subtree and takes the fast path only when all of these hold
(`internal/layout/paint_restyle.go`): the subtree has the same elements,
order, and text as the kept boxes and operations; each changed element
differs from its kept style in `background-color` and in no other field; each
changed element is a plain `block`, `flex`, `grid`, or `flow-root` box with one
solid, unclipped fill, no image, blend, or corner shape; the subtree holds no
table, replaced box, or image reference; and the kept window holds exactly one
operation with the old color, a rectangle fill over the border box. The batch
then rewrites that fill in its private copy and points the retained styles at
the new ones. Any other case, including `color`, border, outline, size, or
display changes, runs the ordinary relayout. A hover on 64 glass cards went from
about 4,800 allocations and 3.0 MB per patch to 134 allocations and 1.1 MB;
the remaining bytes are the private copy of the operation list the batch makes
so `prev` stays intact.

`html.Document.SetAttribute(id, name, value)` writes one attribute on the
element with that id. It returns false when no element has that id, or when the
attribute name is empty (`html/attribute.go:18`). `html.Document.SetText(id,
text)` replaces the element's text content the way the DOM `textContent` setter
does: one text node, every child dropped (`html/attribute.go:44`). Both edit the
parsed tree in place, so the next cascade and the next layout see the change.
An attribute the element already carries keeps its stored spelling, a new one
is stored lowercased, and an empty attribute name changes nothing.

`html.Document.DirtyIDs()` returns the sorted ids marked by successful
`SetAttribute` and `SetText` calls. `DirtyStructural()` reports whether a
`SetText` call changed the child shape, and `ClearDirty()` resets the set
after the style and layout runs adopt it. No layout path consumes these
accessors yet; they are host-facing bookkeeping.

`layout.RelayoutElement(ctx, doc, prev, elementID, options)` returns an
`ElementPatch` (`layout/relayout_element.go:34`):

| Field | Meaning |
|-------|---------|
| `Display *Display` | The whole patched page. Adopt this display; it replaces `prev` |
| `Ops []DisplayOp` | The patched element subtree's operations, in page coordinates, in source order |
| `OpOwners []int` | The nearest owner box index for each operation, the rule `Display.OpOwners` uses |
| `Boxes []Box` | The element's box and its descendants' boxes, in document order, in CSS pixels |
| `Old image.Rectangle` | Where the element sat in `prev`, in CSS pixels |
| `New image.Rectangle` | Where it sits after the patch, in CSS pixels |

`Display` is the authoritative result. The engine splices the subtree into the
retained placement, so the page's operation list, paint order, owners, boxes,
and page breaks are rebuilt together. Copying `Ops` and `Boxes` into `prev` by
hand is not the contract: the operation indices and owners after the element
can move even when the element keeps its size.

`Old` and `New` are whole CSS pixels, because the engine rounds the box when it
reports the bounds (`layout/relayout_element.go:208-212`). A patch that only
changes paint keeps the element in place and keeps its size, so `Old` and
`New` are equal. A size change widens the rebuild to the nearest size-stable
ancestor, so a successful patch can move siblings. `Ops`, `OpOwners`, and
`Boxes` describe the element subtree on its own, so its root box has
`ParentIndex` -1. They are for inspection and diagnostics; a host that adopts
`patch.Display` does not rebase them.

The element is found by id in the styled document's tree, so the host edits the
tree first. `options` carries the image resolver, so a host that resolves
images passes the same `layout.Options` it gave `DisplayListOptions`; without a
resolver an image inside the element paints nothing. A missing id gives
`layout.ErrNoElement`, a missing previous display gives `layout.ErrNilDisplay`,
a display without the retained layout state gives
`layout.ErrNoRetainedState`, and a nil document or a nil context gives
`layout.ErrNilDocument` or `layout.ErrNilContext`.

### When the engine refuses a patch

The engine patches one block or table subtree in place. Table-internal
elements (a cell, a row, or inline content in a cell) patch through the
owning table and splice only when the grid does not move. It refuses, and
returns an error, when the element is neither a block nor a table box, when
the document root carries the canvas fill, when the subtree holds a float, a
sticky box, an anchored element, or a named flow, when an anchored box sits
outside the subtree, when an ancestor carries a transform or an opacity
below 1, when the document uses `@container` rules, or when growth reaches
the root. A size change that has a size-stable ancestor widens to that
ancestor instead of refusing. Each refusal protects state the kept placement
does not carry, so the host falls back to a full layout.

`Old` and `New` stay the named element's box even when a patch widens to an
ancestor or retargets a table cell. Repaint the widened range, or keep a
full-layout fallback.

The refusal errors come from `internal/layout` and are wrapped by
`RelayoutElement`. They are not exported sentinels. A host that wants to fall
back should treat any `RelayoutElement` error as "lay the page out again". The
exported sentinels cover caller mistakes: a nil display, a missing element, a
display without retained state, a nil document, and a nil context.

`RelayoutElement` mutates the placement `prev` was built from and returns the
fresh whole-page display. Use `patch.Display` after the call and treat `prev`
as stale. The engine does not lock the retained state, so one display must not
be patched from two goroutines at once.

### What the host does with the patch

1. Replace the display the host holds with `patch.Display`.
2. Repaint the union of `patch.Old` and `patch.New`, or the widened range when
   the patch escalated. On a paint-only patch the two rectangles are equal.
3. If the call returned an error, lay the page out again and replace the
   display with that result.
4. Call `prev.Release()` after adopting `patch.Display` when the patch display
   keeps its own result. A display built without `Options.RetainState` already
   dropped its placement, so `Release` is a no-op. Release only when no reader
   will use that display; released slices are not zeroed.

The engine hands back the element's part as well, so a host can inspect the
subtree without walking the whole page. The page the host draws is
`patch.Display`.

## Hover scopes

`css.Document.HoverChangedScopes(previous)` returns the outermost id-bearing
subtrees whose hover-dependent selector matches changed between the
`previous` hover id and the document's current hover id. An empty result
with `true` means no match changed. `false` means no safe scope exists or
the document is nil, so the caller must lay out the page. A changed element
without an id uses its nearest id-bearing ancestor. The helper caches at
most four selector lists, 1024 outcomes, and 512 KiB of key bytes.

## Timelines and triggers

Blinkless draws one still picture. It has no clock, no scroll offset, no pointer, and no event loop. So it splits the work with the program that shows the page, called the host.

The engine reads the CSS, checks it, applies the cascade, and puts the result on each `layout.Box`. That covers:

- named scroll and view timelines (`Box.Timelines`, `layout/timeline.go`)
- `timeline-scope` (`Box.TimelineScope`) and `pointer-timeline` (a `Box.Timelines` entry of kind `pointer`)
- timeline triggers with their activation and active ranges (`Box.TimelineTriggers`, `layout/trigger.go`)
- event triggers (`Box.EventTriggers`)
- `interest-delay` (`Box.InterestDelay`) and `interactivity` (`Box.Interactivity`)

The host does everything that needs time or input. It reads scroll offsets and pointer positions, turns them into progress from 0 to 1, looks up dashed names such as `--page`, compares progress with each range, watches clicks and keys, runs the hover timer, and skips hits and focus on an element whose `interactivity` is `inert`. The OwnFrame example `examples/blinkless-scroll` does this against `testdata/css/v012/scroll/page.html`.

A range edge is exported as written: a keyword, a range name such as `cover`, and a percentage or pixel offset. The engine does not turn it into a number, because the number depends on the host's viewport and scroll size (`layout/trigger.go`).

## Errors

`html.Parse`, `css.Apply`, and `layout.DisplayList` return errors for a bad document, a bad size, or a nil context. `errors.Is` matches `css.ErrBadSize`, `css.ErrNilContext`, `layout.ErrNilContext`, and `layout.ErrNilDocument`.

## Limits

`html.Parse` rejects a source over 64 MiB (`html.MaxParseBytes`). `html.ParseWithLimit` takes another bound, and a non-positive limit uses 64 MiB. `markup.Parse` uses the same 64 MiB bound. `css.Parse` returns an error when the stylesheet is over 32 MiB. Element nesting stops at 1024. The 0.0.2 note lists the other caps.

## WASM drawing-list JSON

`bindings/wasm` wraps the same display-list call (`layout.DisplayListOptions`)
for browsers. The browser build exports `blinklessWASM(requestJSON, progressFn)`.
The native build of the same package produces the identical payload, which the
tests and the consumer check use as the reference:

```sh
go run ./bindings/wasm -fixture testdata/wasm/sample.html -width 640 -height 480
```

One request returns one versioned JSON document. This section is the schema.
The executable form is `bindings/wasm/drawing_list.go`; the fixture contract
is `testdata/wasm/manifest.json`, and `scripts/wasm-consumer-check.mjs` runs
the browser build under Node and compares its result operation by operation
with the native one for the same fixture.

### Request

```json
{ "html": "<!DOCTYPE html><p>hi</p>", "mode": "display", "width": 640, "height": 480 }
```

| Field | Meaning |
|-------|---------|
| `html` | Required inline HTML, UTF-8, at most 4 MiB |
| `mode` | Optional. Defaults to `display`, the only accepted value |
| `width` | Viewport width in CSS pixels, 0 to 4096. 0 lays out at 1024 |
| `height` | Viewport height in CSS pixels, 0 to 4096. 0 follows the width |

Obsolete modes (`png`, `jpeg`) and writer fields (`pageSize`, `orientation`,
`padding`, `quality`) are rejected. Unknown JSON fields are an error.

### Response envelope

```json
{ "ok": true, "mode": "display", "mime": "application/json",
  "schema": "blinkless.drawinglist/1", "version": "0.0.2",
  "width": 640, "height": 480, "bytes": "<Uint8Array>" }
```

`bytes` holds the UTF-8 JSON document below. `version` is the adapter build
version; `schema` names the payload contract. A failure returns
`{ "ok": false, "error": { "code": "...", "message": "..." } }` with a stable
code: `invalid_request`, `resource_limit`, `timeout`, `render_error`, or
`internal_error`.

### Result document

| Field | Type | Meaning |
|-------|------|---------|
| `schema` | string | `blinkless.drawinglist/1` |
| `version` | number | Schema major version, currently `1` |
| `units` | string | `points` for every operation coordinate |
| `width`, `height` | number | Canvas size in CSS pixels |
| `pxPerPt` | number | Multiply an operation coordinate by this to reach CSS pixels. Value 96/72, the same number as `layout.Display.PixelPerPoint` |
| `ptPerPx` | number | Reciprocal of `pxPerPt`, value 72/96, the same number as `layout.Display.PointsPerPixel` |
| `ops` | array | Operations in source order, one entry per `layout.DisplayOp`; an upright vertical text run (Chinese, Japanese, Korean) is one unrotated `text` entry per glyph, as `layout.Display.ExpandUprightText` splits it |
| `order` | array | Indexes into `ops` in paint order |
| `boxes` | array | Element border boxes and host-facing animation, transition, trigger, and view-transition metadata in CSS pixels, document order |
| `keyframes` | array, omitted when empty | Parsed `@keyframes` rules in stylesheet source order |
| `groups` | array | Blend and isolation groups referenced by `ops` |
| `fonts` | array | Font faces referenced by text and bullet entries |
| `images` | array | Encoded image payloads referenced by image entries |

### Units and baselines

Operation geometry (`x`, `y`, `w`, `h`, `width`, `size`, `letterSpacing`,
`inkDescent`, and grid segments) is in canvas points, y down from the
top-left. The top-level `width` and `height` and every box are in CSS pixels.
One CSS pixel is 0.75 points, so `cssPx = pt * pxPerPt`.

For `text` and `bullet` entries, `y` is the baseline, not the top of the run.
`h` stays the line box height, and `inkDescent` is the glyph descent below the
baseline. The ascent in points for a run is
`font.ascent / font.unitsPerEm * op.size`.

### Paint order

`ops` is source order. `order` is a permutation of `0..len(ops)-1`: replay
`ops[order[0]]`, then `ops[order[1]]`, and so on, so z-index, the outline
layer, and chrome placement come out the way the native painters layer them.
Entries with kind `noop`, `unknown`, `groupBegin`, `groupEnd`, and `linkURI`
paint nothing; skip them during replay.

### Operation entries

Every entry carries the fields it needs; absent optional fields are omitted.

| Field | Type | Meaning |
|-------|------|---------|
| `id` | number | Stable logical identity. Pagination may split one operation into fragments that share this ID |
| `kind` | string | Operation kind (table below) |
| `kindValue` | number | Raw native `layout.DisplayKind` value for cross-checking |
| `x`, `y`, `w`, `h` | number | Canvas points, y down; for text and bullet `y` is the baseline |
| `r`, `g`, `b` | number | Color channels, 0 to 1 |
| `alpha` | number | The operation's own color alpha |
| `opacity` | number | Effective opacity: element opacity folded with `alpha`, the same number as `layout.DisplayOp.Opacity`. Paint with `opacity`, not the product of the parts |
| `width` | number | Stroke width in points |
| `size` | number | Font size in points (text and bullet) |
| `letterSpacing` | number | Letter spacing in points (text) |
| `inkDescent` | number | Glyph descent below the baseline (text and bullet) |
| `rotateDeg` | number | Glyph rotation around the baseline origin |
| `text` | string | Raw shaped-run text. Apply `textTransform` before drawing |
| `font` | string | Font table reference (text and bullet) |
| `image` | string | Image table reference (image) |
| `alt` | string | Image alt text |
| `uri` | string | Link target (linkURI) |
| `blendMode` | string | CSS mix-blend-mode value; absent means normal |
| `group` | number | Owning group ID from the groups table |
| `groupMark` | string | `begin` or `end` on a group boundary entry |
| `transform` | object | Baked affine transform, present when the native `xformSet` is true |
| `radii` | object | Rounded corner geometry for fillRect and strokeRect |
| `segments` | array | Ordered line segments of a gridRun |
| `cornerPath` | object | Command list of a path entry: `{ stroke, commands }`. Commands replay in order and end with a close |
| `textTransform` | string | CSS text-transform value to apply to `text` |
| `textLanguage` | string | OpenType language override |
| `textAutospace` | string | text-autospace value |
| `fontFeatures` | string | OpenType feature list used for shaping |
| `strokeMask` | number | Side bitmask for a rounded strokeRect; absent means all sides |
| `lineInset` | number | Inward paint side for a mixed-width border line |
| `bold`, `fakeBold`, `fakeOblique`, `noFakeBold` | boolean | Requested weight and synthesis gates; `fakeBold` means double-strike, `fakeOblique` means skew |
| `isJPEG`, `isBackground`, `fixed`, `pinned`, `positioned` | boolean | Paint metadata |
| `stickyID`, `zIndex`, `zIndexSet` | number, number, boolean | Stacking metadata |
| `outline` | boolean | CSS outline operation; paints above descendant content |

Operation kinds:

| `kind` | Paints | Payload |
|--------|--------|---------|
| `fillRect` | Filled rectangle | `radii` when rounded |
| `strokeRect` | Stroked rectangle | `width`, `strokeMask`, `radii` |
| `line` | One stroked segment | `width`, `lineInset` |
| `text` | Shaped text run | `text`, `font`, `size`, baseline `y` |
| `bullet` | Generated list marker | `text`, `font`, baseline `y` |
| `image` | Encoded image | `image` reference; `x/y/w/h` is the target box |
| `linkURI` | Nothing | `uri` |
| `gridRun` | Collapsed table grid | `segments`, replayed in order |
| `path` | Corner-shape outline | `cornerPath` commands; `stroke` marks the border stroke. A `round` box never uses this kind |
| `groupBegin`, `groupEnd` | Nothing | `group`, `groupMark` |
| `noop` | Nothing | Deactivated by clipping; skip |
| `unknown` | Nothing | Unset kind; skip |

A `path` entry is the outline of a box whose `corner-shape` is not `round`:
`cornerPath.commands` carries `{ verb, pts }` entries with the verbs `moveTo`,
`lineTo`, `quadTo`, `cubicTo`, and `close`, in canvas points. `pts` holds one
point for move/line, two for quad, three for cubic, and is omitted for close.
`cornerPath.stroke` marks the border-stroke path; the background fill omits
it. A box with the initial `round` corner shape keeps `fillRect`/`strokeRect`
entries with `radii` and never uses `path`. The kind constant lives at
`internal/layout/corner_path.go:19`; the outline is built in
`internal/layout/corner_shape_paint.go:81`.

### Element boxes

Each box has `id`, `tag`, `x`, `y`, `w`, and `h`. Coordinates and sizes are
CSS pixels in document order, from the same placement as the operations.
`action` is the `data-action` attribute and `text` is descendant text. Empty
optional fields are omitted. Use boxes for hit testing; use operations for
painting. The public fields are defined by `layout.Box` in
`layout/layout.go:10-28` and encoded by `drawBoxJSON` in
`bindings/wasm/drawing_list.go:221-238`.

When present, `animations` and `transitions` are arrays of CSS list items.
Animation entries contain `name`, `durationMs`, `timingFunction`,
`iterationCount`, `direction`, `fillMode`, `playState`, `composition`,
`delayStartMs`, `delayEndMs`, `timeline`, `rangeStart`, `rangeEnd`, and
`rangeCenter`. `durationAuto` and `iterationInfinite` are optional flags;
`trigger` is optional. Transition entries contain `property`, `durationMs`,
`delayMs`, `timingFunction`, and `behavior`. All `*Ms` values are
milliseconds. The numeric time values are converted from CSS `s` or `ms`
values; timing functions, timelines, and range values remain CSS strings.
The fields and units come from `layout.Animation` and `layout.Transition`
(`layout/layout.go:30-59`), with list alignment and time conversion in
`internal/layout/animation_transition.go:78-140`.

`triggerScope`, `viewTransitionName`, `viewTransitionClass`,
`viewTransitionGroup`, and `viewTransitionScope` carry the accepted cascaded CSS value
on the box. These strings do not activate triggers or run a view transition.
The engine returns a static drawing list: it does not advance animation time,
compare two layouts, interpolate transition values, dispatch events, or
capture and compose view-transition snapshots. A host must provide that work
if it uses these fields.

### Keyframes

The optional top-level `keyframes` array contains rules in stylesheet source
order. Each rule is `{ name, keyframes }`; each keyframe is
`{ offset, declarations }`, where `offset` is a number from 0 through 1 and
each declaration is `{ property, value }` with the raw CSS value. Repeated
names remain in the array; a consumer selects the last rule with a matching name.
Declarations marked `!important` are omitted. The public types are in
`layout/layout.go:62-79`; `layout/displaylist.go:286-313` copies the rules to
the display list and filters important declarations. The WASM result encodes
that list as `keyframes` in `bindings/wasm/drawing_list.go:47-72,379-394`.

Keyframes and timing data are inputs for a host. Blinkless does not sample
them to produce changing frames.

### Blend and isolation groups

`groups` entries are `{ id, mode, isolate, parent, mask, maskBorder }`. `mode` is the CSS
mix-blend-mode value, empty when no blend mode is set. The Go
`layout.DisplayGroup` type also carries `BackdropFilter`, the CSS filter list
for the element. The WASM JSON does not add that field in 0.1.1. `isolate` marks a group
whose initial backdrop is transparent; `parent` is the enclosing group ID and
is absent at the page root. Operations inside a group carry its `group` ID.
`groupBegin` and `groupEnd` entries delimit the group in `ops`; they paint
nothing. A mask group contains the element's paint and its descendants. The
boundary operations carry the element bounds. Layout creates and closes these
groups in `internal/layout/layout.go:982-1120`.

When `mask` is present, replay the group's operations into a temporary
surface, apply the listed mask layers to that surface, then composite it into
the parent group. Each layer has a CSS image `source`, an optional `image` ID
in the images table, and its `mode`, `composite`, `position`, `repeat`, `size`,
`origin`, and `clip` values. The layer order follows the CSS comma-separated
values. Layout resolves layer fields in `internal/layout/mask_paint.go:25-109`.
When an image source cannot be resolved, the layer settings remain available
and its `image` field is omitted.

A `maskBorder` object carries the element's mask-border frame: the CSS image
`source`, its resolved bytes, `slice` insets in source pixels, the `fill`
flag, `width` and `outset` in points, the `repeat` pair, and `mode`. The host
applies the frame; layout emits no image operations for it.

For a direct image, `match-source` becomes alpha mode. For an external SVG
`<mask>` fragment, Blinkless rasterizes the mask's child paint to PNG and
stores the mask result in the alpha channel. The WASM record sets
`preprocessed: true` for that PNG, so the consumer should use its alpha
channel directly. SVG mask mode and `mask-type` handling live in
`internal/svg/mask.go:41-114`; the WASM fields are written in
`bindings/wasm/drawing_list.go:205-231,578-603`.

### Font references

`fonts` entries are `{ id, postScriptName, unitsPerEm, ascent, descent,
capHeight, xHeight, byteLength, bytes }`. `bytes` is the raw SFNT face, base64
encoded, ready for an independent shaper. Metrics are in font units; divide by
`unitsPerEm` and multiply by the operation `size` for points. The `id` is
`f-` plus a truncated SHA-256 of the face bytes, so the same face keeps the
same ID across runs and runtimes, and two operations that use one face share
one entry.

### Image payload references

`images` entries are `{ id, format, pixelWidth, pixelHeight, byteLength,
bytes }`. `bytes` is the encoded payload, base64 encoded; `format` is `png`,
`jpeg`, or `binary`. The `id` is `i-` plus a truncated SHA-256 of the
payload, so identical payloads share one entry. Image operations keep the
target box in points and point at this table; a browser source must be a
`data:` URL, since inline input has no base URL and no IO. Mask layers may
also point at this table; SVG `<mask>` sources are stored as rasterized PNG
masks.

### Limits

| Limit | Value |
|-------|-------|
| Inline HTML | 4 MiB |
| Viewport side | 4096 CSS pixels |
| Serialized result | 32 MiB |

A result over the serialized limit fails with code `resource_limit`; it is
never truncated.

