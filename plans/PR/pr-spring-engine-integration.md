## Summary

- Add the three engine pieces that ownframe's spring motion is waiting on: computed margin and padding on `layout.Box`, a relayout that applies overrides for several elements in one pass, and a per-op tint for gradient and image text fills.
- One integration branch carries all three, since they touch neighbouring files in `layout/` and `internal/layout/`.

---

## Motivation / context

- Issue #68 asks for per-box computed margin and padding, so a host can spring `margin` and `padding` from the laid-out value.
- ownframe's layout springs relay out one element per call, and the engine keeps no override between calls, so two sprung siblings in one containing block could not both hold their size.
- ownframe's color springs cannot recolor text painted with a gradient or an image: the display list carries that paint as an encoded image with no stops to mix.
- Issues: see **Related issues**

---

## Changes

### Box spacing (`layout/`, `internal/layout/`)

- `layout.Box.Margin` and `layout.Box.Padding` are `[4]float64` in CSS pixels, ordered top, right, bottom, left. An auto margin reads as 0. After an element override the overridden element reports the override it was laid out with.
- A hover or class patch that changes only margin or padding used to take the paint-only path, which reused the kept boxes and left the old spacing in place. `sameBoxSpacing` in `internal/layout/relayout_subtree.go` sends such a patch down the normal path.
- Tests: `layout/box_spacing_test.go`, and the existing `TestRelayoutElementsRootMarginMatchesFullLayout` parity test.

### Several elements in one relayout (`layout/`, `internal/layout/`)

- `layout.RelayoutElementsWithOverrides` applies every named element's overrides to the cascade together and places the containing block once. The one-element call keeps no override between calls, so patching two siblings with two calls left only the second at its size.
- Elements are grouped by the block a one-element patch would re-place. A block nested inside another group's block joins that group. Blocks that do not nest are patched one after the other.
- Targets and override values are validated before the first block is built, so most refusals leave the previous display untouched. A build-time failure after an earlier block was patched returns the patched display with an error that wraps the new `ErrPartialRelayout`.
- Code: `internal/layout/relayout_elements_override.go`, with a small refactor of `buildOverrideTarget` and `inheritOverriddenStyle`. Tests: `layout/relayout_elements_override_test.go`.

### Text fill tint (`internal/layout/`, `layout/`)

- `Op.SetTextFillTint(r, g, b, mix)` and `Op.TextFillTint()` let a host recolor the gradient or image paint of a text run (`TextFillImage`) toward a color without touching the shared image bytes. The tint lives on the op's extra payload and is part of `SameExtra`. The hot op record stays 256 bytes, and rewriting a tint allocates nothing.
- The host mixes at draw time. Only the fill layer is tinted; `TextStrokeFillImage` is not.
- Tests: `internal/layout/text_fill_tint_test.go`.

### Docs

- `CHANGELOG.md` (Unreleased) has one entry for each piece.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Spacing is read once per box. The multi-element call does one block placement for all elements of a block instead of one per element. |
| **Memory** | Not measured. `Box` grows by two `[4]float64`. The tint adds four numbers to the op's extra payload and no allocation. |
| **Behavior / correctness** | A patch that only changes margin or padding now relayouts instead of reusing stale boxes. Everything else is additive. |
| **API / CLI** | New: `Box.Margin`, `Box.Padding`, `RelayoutElementsWithOverrides`, `ErrPartialRelayout`, `Op.SetTextFillTint`, `Op.TextFillTint`. |
| **Dependencies** | None. |
| **Binary size / build time** | Not measured. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `go test ./layout`
- [x] `go test ./internal/layout` (full package; passed in 5 later runs, and failed once in the first run on `TestCrossLayoutSharesCompiledIndex`, which passes alone and passes on `master`, so it looks like an existing flaky test)
- [x] The new tests at `-count=10` and `-count=20`
- [x] `gofmt` and `go vet ./layout ./internal/layout`
- [ ] `make test`, `make lint`, `make golden` (left to CI; not run locally)
- [ ] `make claim-scan` (left to CI)
- [ ] Rotated or projected gradient text under a tint has no test
- [ ] The ownframe side of each piece was run against these branches with a scratch `go.work`; see the ownframe integration PR

### Commands

```sh
go test ./layout
go test ./internal/layout
go vet ./layout ./internal/layout
```

---

## Screenshots / sample output

No visual surface changed in blinkless itself. The display lists change only through the new accessors.

---

## Related issues

- Closes #68
- Relates to the ownframe integration PR that uses these three pieces (to be linked once opened)

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/PR/pr-spring-engine-integration.md`

---

## Follow-ups (out of scope)

- The CSS width and height animation driver still relays out one element per request. It can move to `RelayoutElementsWithOverrides` later.
- Expose gradient stops on text ops if a host needs a recolored gradient instead of a cross-fade between the gradient and a tint.
- Cut a release, so ownframe can bump its pin from `v0.1.15` and drop its scratch `go.work`.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 14 | 1125 | 13 |
| `.md` | 2 | 146 | 0 |
| **Total** | **16** | **1271** | **13** |
