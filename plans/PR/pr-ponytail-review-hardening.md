## Summary

- A whole-repo audit found many places where one small hostile input could hang or crash the engine, plus several wrong results. This PR fixes the 19 findings rated "must fix" or "should fix". Every fix has a regression test.

---

## Motivation / context

- Audit scope: all of blinkless, read by five reviewers in parallel, with the top findings re-checked in code.
- Load assumed: a library that often reads untrusted HTML and CSS, including in the wasm build.
- Left out on purpose: about 15 smaller findings (see **Follow-ups**).
- Issues: see **Related issues**.

---

## Changes

### HTML parser and public API

- Foster parenting and the open-element stack scan from the end, not the start. A table followed by 100k `<div>` was quadratic (`internal/html/tree.go`, `formatting.go`).
- `Walk` skips a subtree that is too deep and keeps going. It used to end the whole walk, so later nodes and `<style>` blocks were lost (`internal/html/html.go`).
- Attribute caps are 1 MiB per value and 4 MiB per element. A 100 KB data-URI `src` was dropped before.
- `SetInnerHTML` and `AppendHTML` use the real fragment parser. Raw-text parents and `<template>` work, and parent plus fragment depth is capped (`html/mutate.go`).
- `markup.Parse` uses the same 64 MiB source limit as `html.Parse`.
- Docs: four places said `html.Parse` has no size cap. That was stale.

### CSS

- Resolved custom-property values are capped at 64 KiB. A 1 KB `var()` doubling chain used to run out of memory.
- `@layer` nesting counts toward the parse depth cap.
- String and comment scanners honour backslash escapes. `content:"\""` no longer drops the whole stylesheet.
- `:not`, `:is` and `:where` keep hover, focus and active state. `nth-child(2n + 1)` accepts spaces. `:has(> a b)` tries other candidates. `:only-child`, `:nth-last-child` and `:empty` now match.
- NaN and Inf are rejected in numbers, colors and lengths.

### SVG, fonts and loading

- SVG tag scans move past each tag. A run of `<` characters used to be quadratic and held the global canvas lock.
- The variable-font instance cache clamps axis values and holds at most 32 entries.
- `file:` subresources are blocked when the base URL is http or https.
- New `css.Options.RestrictNetwork` selects the restricted network policy. The default is unchanged.
- Bodies fetched by `css.Apply` are capped at 32 MiB, and idle connections are closed afterwards.

### Layout and wasm

- `text-wrap-style: avoid-short-last-line`, wrapping flex lines and long `animation-name` lists run in linear time.
- Non-finite flex, length, transform and grid values are dropped.
- `Display.Width` and `Height` are clamped and rounded up. `height:1e20px` no longer gives a negative size.
- The text width cache is keyed by font registry.
- A flex item with `flex-grow:0` no longer takes space left by a sibling that hit `max-width`. `flex-shrink` and `flex-basis` are validated.
- wasm: `Err()` also checks the clock against the deadline, and oversize output is refused before it is marshalled.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Removes about a dozen quadratic or unbounded paths. Normal documents are not slower. |
| **Memory** | Caps on custom properties, variable-font instances and fetched bodies. |
| **Behavior / correctness** | Flex regrow, selector matching, canvas size, attribute and `Walk` results change as described above. |
| **API / CLI** | One new field, `css.Options.RestrictNetwork`. One new exported `html` helper in `internal/html`. |
| **Dependencies** | None. |
| **Binary size / build time** | No visible change. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Rigid flex items (`flex-grow:0`) stay at their size after a sibling hits `max-width` | Matches browsers. Give the item `flex-grow` if it should take the space. |
| `Display.Height` rounds up instead of truncating | Hosts that sized a buffer from it get at most one extra pixel. |
| `file:` is refused for subresources of an http(s) page | Load local files from a local base URL. |

---

## Test plan

- [x] `make lint` (golangci-lint, size-check, and the rest of the chain)
- [x] `make golden`
- [x] `make claim-scan`
- [x] Full tests for `./layout`, `./internal/layout`, `./css`, `./html`, `./markup`, `./internal/html`, `./internal/css`, `./internal/svg`, `./internal/load`, `./internal/fonts` and `./bindings/wasm`
- [x] `GOOS=js GOARCH=wasm go vet ./bindings/wasm`
- [ ] `make test` and `make test-race` (left to CI)

### Commands

```sh
make golden
make lint
go test -p 1 -parallel 2 ./layout ./internal/layout
```

---

## Screenshots / sample output

```
no visual surface changed; drawing-list tests (make golden) pass
```

---

## Related issues

- None.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled with real ticket IDs (none exist)
- [x] Filled body committed under `plans/PR/pr-ponytail-review-hardening.md`

---

## Added after the first CI run

- CI `race`: `TestEmulateTagsRewritesAfterSkippedTag` called `emulateTags` without the canvas semaphore, so it raced with a Canvas-backed test. The new SVG tests now take the semaphore, like the #66 helper.
- CI `govulncheck`: `toolchain go1.26.12` and `golang.org/x/net v0.64.0` (with `x/text v0.44.0`) close the standard library and module findings.
- `:disabled`, `:enabled` and `:focus-within` now match. `:focus-within` looks for the focused id below the candidate and spends the shared `:has()` visit budget.
- `grad` angles parse: `parseAngleDeg` and `parseCSSAngle` tested the `rad` suffix first, and `grad` also ends in `rad`. Both reject non-finite numbers.
- Dead code removed: unreachable functions found with `deadcode -test`, their orphaned helpers, the `ErrNilCommand` sentinel, and the unused wkhtmltopdf-era parts of `internal/settings` (clone, page sizes, unit parsing, object roles, PDF profile and version parsing, header, footer, TOC, margin and image types).

## Follow-ups (out of scope)

- The wasm timeout fix is defensive. The claim that the js/wasm runtime never runs the timer goroutine during layout is unverified.
- About 15 smaller findings: stale `RelayoutElement` fingerprint, quadratic `headingGroupEnd` and `tailRemaining`, the rule-count cap running after the parse, `offset-path` length, and some dead code.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 59 | 2388 | 287 |
| `.md` | 5 | 155 | 6 |
| `.txt` | 1 | 5 | 5 |
| **Total** | **65** | **2548** | **298** |
