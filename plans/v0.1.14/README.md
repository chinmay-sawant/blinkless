# v0.1.14 - Remaining unsupported CSS properties

> **Parent:** [plans/README.md](../README.md)
> **Status:** open (0 / 89 implemented)
> **Catalog baseline:** `testdata/css/catalog/properties.json` (785 rows: 688 implemented, 0 partial, 89 unsupported, 8 intentionally ignored)

---

## Overview

This directory is the canonical phase-wise plan for the **89 unsupported CSS properties** remaining in `testdata/css/catalog/properties.json` as of `v0.1.13`. The 8 intentionally ignored browser-UI/page chrome properties (`appearance`, `caret-color`, `cursor`, `page`, `pointer-events`, `resize`, `touch-action`, `user-select`) remain outside this scope.

Each group lives in its own subdirectory with an atomic, 4-phase checklist:

1. **Phase 1 - Blinkless CSS parsing, validation, and cascade:** parse accepted syntax, reject invalid values without clobbering earlier declarations, expand shorthands, wire inheritance where specified, and keep new logic in cohesive files outside `scripts/file-size-allowlist.txt`.
2. **Phase 2 - Blinkless layout, SVG paint, and display-list export:** apply engine-side layout or SVG rasterization where the drawing list owns the effect, and export host-consumed declarations via `layout.Box.Declared` (or typed fields on `layout.Box`) with targeted `go test` proof commands.
3. **Phase 3 - OwnFrame host behavior and `examples/blinkless-all` tab:** implement the host-side behavior and interactive/visual showcase tab inside `../ownframe/examples/blinkless-all/` (plus shared scroll/motion hooks where needed), with automated `go test ./examples/blinkless-all` coverage.
4. **Phase 4 - Manual validation, screenshot validation, and catalog flip:** capture and inspect headless PNG screenshots (`go run ./examples/blinkless-all -tab <id> -png <id>.png`, plus `-demo` frames for interactive groups), run manual window validation (`go run ./examples/blinkless-all -tab <id>`), and only after all automated, screenshot, and manual checks pass, flip each property's `status` from `"unsupported"` to `"implemented"` in `testdata/css/catalog/properties.json`, regenerate `documentation/compatibility-matrix.md` via `python3 scripts/css-catalog-map.py --matrix`, and pass the repository gates.

## Group Ledgers

| Order | Group | Properties | OwnFrame Tab | Checklist | Status |
|---|---|---:|---|---|---|
| 1 | Scroll, scroll snap, overscroll, and scrollbars | 34 | `scroll` | [01-scroll-and-scrollbars/checklist.md](01-scroll-and-scrollbars/checklist.md) | 0 / 34 |
| 2 | SVG fill and stroke extensions | 20 | `svg-paint` | [02-svg-fill-and-stroke/checklist.md](02-svg-fill-and-stroke/checklist.md) | 0 / 20 |
| 3 | Speech and aural CSS | 19 | `speech` | [03-speech-and-aural/checklist.md](03-speech-and-aural/checklist.md) | 0 / 19 |
| 4 | Rhythmic sizing and line grid | 9 | `rhythm` | [04-rhythm-and-line-grid/checklist.md](04-rhythm-and-line-grid/checklist.md) | 0 / 9 |
| 5 | Draft layout, sizing, and values | 4 | `sizing` | [05-draft-layout-sizing-values/checklist.md](05-draft-layout-sizing-values/checklist.md) | 0 / 4 |
| 6 | MathML layout | 3 | `mathml` | [06-mathml-layout/checklist.md](06-mathml-layout/checklist.md) | 0 / 3 |
| **Total** | | **89** | | | **0 / 89** |

## Execution Rules

- Close a `[ ]` row only after the exact command or manual check named on that row succeeds. Never mark `[x]` from intent.
- Work one group ledger per PR or change set so regressions stay isolated and `make catalog-check` / `make matrix-check` stay green at every step.
- Do not grow files listed in `scripts/file-size-allowlist.txt`; place new parsers, layout helpers, and SVG extensions in cohesive sibling files.
- Never run bare `go test ./...`. Use targeted single-package runs during development (`go test ./internal/layout -run '<Test>' -count=1 -p 1`) and Makefile targets at closure.

## Final Release Closure Gate (v0.1.14)

- [ ] All 6 group checklists (`01` through `06`) have every implementation, OwnFrame test, screenshot validation, and manual window validation row closed `[x]`.
- [ ] All 89 properties are flipped from `"unsupported"` to `"implemented"` in `testdata/css/catalog/properties.json` (reaching 777 implemented, 0 unsupported, 8 intentionally ignored).
- [ ] `python3 scripts/css-catalog-map.py --matrix` regenerates `documentation/compatibility-matrix.md` cleanly with zero drift.
- [ ] Full OwnFrame example suite passes: `go test ./examples/blinkless-all` (and `./examples/blinkless-scroll` if touched) in `../ownframe`.
- [ ] Full Blinkless gates exit 0: `make test`, `make golden`, `make lint`, `make claim-scan`, `make catalog-check`, and `make matrix-check`.
