# feat(layout): implement the seven UI properties through the declared store

## Summary

`appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action` and `user-select` were listed as intentionally ignored because a drawing list has no pointer, caret or form chrome. They are now implemented the way `caret-shape` is: the engine checks the value, writes it in one fixed spelling, and exports it as `Box.Declared` so a host can act on it. The catalog goes from 778 to 785 implemented rows with none ignored.

## Changes

- New `internal/layout/declared_ui.go` holds the value rules for all seven: keyword sets, `cursor` image lists with hotspots, `caret-color` color pairs, and `touch-action` gesture ordering (`pan-x`, `pan-y`, then `pinch-zoom`).
- `declared_fields.go` and `declared_nav.go` register the seven names. `cursor`, `caret-color` and `pointer-events` inherit; the other four do not.
- `appearance: none` and `-webkit-appearance: none` now remove the native checkbox and radio widget (`layout_widgets.go`), as Chrome does. The range thumb stays, which `TestBehaviorAppearanceNoneKeepsRangeThumb` pins.
- Catalog rows, the regenerated compatibility matrix, the size allowlist entry for `style_intern_gen.go`, and a corrected comment in `css_behavior_interaction_test.go`.
- New tests in `layout/declared_ui_test.go` (grammar, inheritance, CSS-wide keywords) and `TestBehaviorAppearanceNoneDropsCheckboxAndRadio`.

## Test plan

- [x] `make lint`
- [x] `make golden`
- [x] `make claim-scan`
- [x] `make matrix-check`
- [x] `make test-quick`
- [x] 50 property sheets and 70 golden fixtures rendered to PNG before and after: byte-identical
- [x] Host check: ownframe reads these values on desktop and on a Pixel 7 (touch-action drags)

`make catalog-check` fails on a machine with a sibling `ownframe` checkout missing some animation test files; that is unrelated and passes in a clean copy (785 implemented, 0 ignored).

## Related issues

None.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 7 | 454 | 7 |
| `.json` | 1 | 185 | 40 |
| `.md` | 1 | 10 | 11 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **10** | **650** | **59** |
