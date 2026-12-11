# Settings and errors

`internal/settings` holds the typed settings the engine reads: load policy, CSS media selection, and font discovery paths. Every field has a live consumer. There is no PDF writer and no argv parsing in this tree.

## 1. Responsibility and position in the pipeline

Consumers today:

```text
settings.PdfGlobal            -> internal/fonts           (font path scan, registry)
settings.LoadGlobal/LoadPage  -> internal/load            (loader policy)
settings.LoadPage             -> internal/convert/prepare (document load)
settings.Web                  -> internal/convert/prepare (DOM simplify options)
settings.MediaType / LoadPage -> css                      (sheet collection)
settings.LoadGlobal/LoadPage  -> bindings/wasm            (data: image loader)
```

A second, smaller package is in scope: `internal/errs` owns the shared nil-context sentinel `ErrNilContext`. `ErrNilLoader` lives in `internal/load`. `errs` imports only `errors`.

## 2. Package and file map

| File | Responsibility |
|------|----------------|
| `internal/settings/settings.go` | `LoadErrorHandling`, `MediaType`, `Web`, `LoadGlobal`, `LoadPage`, `PdfGlobal` (font paths only), `DefaultPdfGlobal`, `DefaultLoadPage` |
| `internal/settings/httperror.go` | `HttpStatusError` (HTTP status + URL) and `HttpErrorCode` (404 -> 2, 401 -> 3, else 1) |
| `internal/settings/settings_test.go` | Defaults, enum string edges, `HttpErrorCode` |
| `internal/errs/errs.go` | `ErrNilContext` |

## 3. Key types

| Type | Purpose |
|------|---------|
| `PdfGlobal` | Font discovery: `FontPaths` and `UseSystemFonts`. `fonts.RegistryFromGlobal` reads it. |
| `Web` | `Images`, `PrintMediaType` / `MediaType`, `SimplifyDOM` and its profile, `PrintLinkUnderline` |
| `LoadGlobal` | Shared load policy: `Proxy`, `Allow` prefixes, `EnableLocalFileAccess`, network-policy fields |
| `LoadPage` | Per-page load policy: zoom, block-local-access, load-error handling, auth, headers, media, timeout, `InlineHTML` and `InlineBase` |
| `LoadErrorHandling` | abort / skip / ignore |
| `MediaType` | `MediaUnset` (zero), `MediaScreen`, `MediaPrint`; the zero value stringifies as `ignore` |
| `HttpStatusError` | Load failure carrying status and URL; produced by `internal/load` |

`DefaultLoadPage()` sets `BlockLocalFileAccess: true` and `LoadErrorHandling: LoadErrorAbort`. `DefaultPdfGlobal()` is the zero value: no extra font paths, no system fonts.

## 4. Data and control flow

### 4.1 CSS sheet collection

`css.Apply` maps `Options.Media` to `settings.MediaScreen` / `settings.MediaPrint`, builds a loader from the load policy, and passes `settings.LoadPage{MediaType: media}` into `prepare.NewResourceContext`. `prepare.Document` forwards that `LoadPage` to `loader.Load`.

### 4.2 Font registry

`internal/fonts.RegistryFromGlobal(settings.PdfGlobal)` reads `FontPaths` and `UseSystemFonts` to build a registry. The layout tests are the callers today.

### 4.3 Browser adapter

`bindings/wasm/resources.go` builds a loader from a zero-value `settings.LoadGlobal` and fetches `data:` images with a zero-value `settings.LoadPage`.

## 5. Cross-package dependencies

`internal/settings` imports the standard library only. Settings types flow down into the engine and never back up, so the package cannot depend on load, css, or layout.

| Package | Direction of use |
|---------|------------------|
| `internal/load` | `NewLoaderWithError(settings.LoadGlobal)`, `Load(..., settings.LoadPage)`, emits `settings.HttpStatusError` |
| `internal/convert/prepare` | `Document(..., settings.LoadPage, ...)`, `settings.Web` |
| `css` (public) | media type and `LoadPage` for sheet collection |
| `internal/fonts` | `RegistryFromGlobal(settings.PdfGlobal)` |
| `bindings/wasm` | zero-value load policy for `data:` images |
| `internal/errs` | shared nil-context sentinel used by load, prepare, render, and layout |

## 6. Design decisions

- **Only options with a consumer get a field.** Inert wkhtmltopdf keys (`dpi`, `javascript`, `plugins`, `log-level`, `js-delay`, `user-style-sheet`, `produce-forms`, and more) have no field. The former PDF and image model (page size, margins, headers, TOC, PDF version and profile, image crop) was removed because nothing read it.
- **Typed structs only.** There is no dotted-key `Set`/`Get` surface. Adding a setting touches the struct and its default.
- **`HttpStatusError` stays in `settings`** because it carries data (status, URL) and keeps the exit-code mapping next to the vocabulary that defines it.
- **`ErrNilContext` has one home** so `errors.Is` works across packages.

## 7. Security considerations

- Local file access is denied by default. `DefaultLoadPage()` sets `BlockLocalFileAccess: true`, and `LoadGlobal.EnableLocalFileAccess` is false by default. The gate is `EnableLocalFileAccess && !BlockLocalFileAccess` in `load.fileAccessAllowed`, with `Allow` prefixes as the only widening path.
- Proxy config must be an absolute `http` or `https` URL.
- `HttpStatusError` carries only status and URL.
- Timeouts and caps are typed in `LoadPage.Timeout` and enforced by `internal/load`, not by this package.

## 8. Testing

`settings_test.go` covers the defaults, the enum string edges (`LoadErrorHandling(42)` and `MediaType(7)` stringify as `unknown`, `MediaType(0)` is `MediaUnset`), and `HttpErrorCode` (404 -> 2, 401 -> 3, 500 -> 1).

## 9. Related documents

- Siblings in this directory: [01-entrypoints-cli.md](01-entrypoints-cli.md), [02-library-api.md](02-library-api.md), [04-load.md](04-load.md), [05-html-parser.md](05-html-parser.md), [06-css.md](06-css.md), [07-layout.md](07-layout.md), [08-convert-pipeline.md](08-convert-pipeline.md), [10-imageout-svg.md](10-imageout-svg.md), [README.md](README.md).
- Top level: [../architecture.md](../architecture.md), [../library-api.md](../library-api.md), [../THREAT-MODEL.md](../THREAT-MODEL.md), [../compatibility-matrix.md](../compatibility-matrix.md), [../deferred.md](../deferred.md).
