## Summary

Fixes text colour alpha, table margins and several margin-collapsing cases, and adds a background repaint hook for gowkhtmltopdf's pagination.

---

## Motivation / context

- Follow-ups found while doing [#92](https://github.com/chinmay-sawant/blinkless/pull/92).

---

## Changes

- Text: `color` alpha reaches text, bullets, control text and decorations (`internal/layout/text_color_alpha.go`).
- Margins: tables honour horizontal and auto margins; top margins pass through parents; floats and empty blocks collapse as in Chrome (`margin_collapse_through.go`).
- Backgrounds: `PrintBox.RepaintBackground` (`background_regrow.go`).

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Margin spacing moves in some documents; translucent text looks lighter |
| **API / CLI** | Adds `Op.TextFlatAlpha()` and `PrintBox.RepaintBackground` |
| **Dependencies** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make lint` (with size check)
- [x] `make claim-scan`
- [x] New tests, plus margin, float, table and relayout tests, run locally
- [ ] Full suite (CI)

---

## Related issues

- Relates to #92

---

## Follow-ups (out of scope)

- Grid ignores item margins.
- A cell's intrinsic width ignores a nested block's margin.
- Gradients and images on `table`, `tr` and `td` are not painted.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 26 | 971 | 256 |
| `.md` | 2 | 79 | 0 |
| `.txt` | 1 | 4 | 4 |
| **Total** | **29** | **1054** | **260** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
