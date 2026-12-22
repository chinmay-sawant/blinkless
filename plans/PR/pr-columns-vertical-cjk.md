## Summary

Fixes column splitting, inline content and rules in column boxes, and vertical and CJK text.

---

## Motivation / context

- Problems left over from [#95](https://github.com/chinmay-sawant/blinkless/pull/95).

---

## Changes

- Column boxes: paragraphs, lists, images and floats split across columns and pages (`multicol_flow.go`); inline content shares lines (`multicol_kids.go`).
- Column rules: colour parsing, cascade order, line styles and end caps (`gap_rule_line.go`).
- Vertical text: pseudo content, inline-blocks, images and relative spans flow down the column; CJK stands upright.
- CJK line breaking follows Chrome (`inline_cjk_break.go`).

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Column, vertical and CJK documents can lay out differently |
| **API / CLI** | New `PrintBox.WritingMode` and upright glyph helpers |
| **Dependencies** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make lint`
- [x] `make claim-scan`
- [x] New and affected tests, run locally
- [ ] Full suite (CI)

---

## Related issues

- Relates to #95

---

## Follow-ups (out of scope)

- Column boxes with a fixed height, and image output, still keep paragraphs whole.
- Vertical text beside floats or form controls still uses the old path.
- The wasm drawing list draws upright CJK turned.
- Font vertical glyph forms are not applied.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 42 | 3145 | 371 |
| `.md` | 2 | 79 | 0 |
| `.txt` | 1 | 2 | 2 |
| **Total** | **45** | **3226** | **373** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
