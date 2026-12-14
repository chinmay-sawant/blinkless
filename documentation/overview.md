# Overview

blinkless is a pure-Go HTML and CSS layout engine. It returns a drawing list. It does not write PDF files, it does not encode a page bitmap, and it does not start a browser.

The module path is `github.com/chinmay-sawant/blinkless`. Direct dependencies are `go-text/typesetting` (glyph positioning) and `tdewolff/canvas` (SVG images). Default builds use `CGO_ENABLED=0`.

## Pipeline

```text
HTML + CSS
        -> html.Parse
        -> css.Apply
        -> layout.DisplayList
```

`layout.DisplayList` returns the drawing list. Each operation is a filled or stroked rectangle, a line, a text run, an image, a link target, a list marker, or collapsed table border segments. Coordinates are canvas points, y down. The engine does not encode that list as a page PNG or JPEG.

`v0.2.0` is the current release (minimum Go `1.26.12`). It adds opt-in pagination exports for PDF backends (`layout.Options.IncludePagination`, `Display.Pagination`, `Display.AnchorVisible`, `html.Document.Title`/`Lang`, `css.Document.PageRules`), public host options (`css.Options.BaseURL`/`Fetch`/`FontPaths`/`RestrictNetwork`, `layout.Options.Zoom`/`NoBackground`), spring-motion APIs (`Box.Margin`/`Padding`, `layout.RelayoutElementsWithOverrides`, `Op.SetTextFillTint`/`TextFillTint`), hostile-input hardening (blocking `file:` subresources from `http(s)` bases and dropping the loader cookie jar), and allocation fixes. The output is still the drawing list. Resource caps still apply: a stylesheet over 32 MiB is rejected, element nesting stops at 1024, `html.Parse` and `markup.Parse` reject a source over 64 MiB (`html.ParseWithLimit` takes another bound), and SVG text is removed before raster. Details are in `CHANGELOG.md`.

An image operation keeps the source bytes. When orientation or a clip cannot stay in those bytes, that one operation is re-encoded as a PNG. That bitmap fallback is part of the list. It is not a picture of the page.

## What it is for

- A drawing list a host program can replay
- HTML and CSS placement for invoices, receipts, and simple pages

## What it is not

- A PDF writer. Page files, xref, embedded font programs, PDF profiles, outlines, and tables of contents are not produced.
- A browser. JavaScript does not run. CSS coverage is the subset in the compatibility matrix.
- A pixel match for Chrome.

## Fonts

Faces live in `internal/fonts/assets`. `LoadDefaultFaces` supplies Liberation and DejaVu. Extra faces come from configured font directories and `@font-face`.
