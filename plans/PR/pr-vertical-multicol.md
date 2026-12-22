## Summary

Vertical text now stays inside its line box, and multi-column text reads in order across pages.

---

## Motivation / context

- Two problems left over from [#94](https://github.com/chinmay-sawant/blinkless/pull/94).

---

## Changes

- Vertical and sideways runs take their baseline from inside the column (`internal/layout/inline_vertical_flow.go`).
- Paginated multi-column text is cut into pages of columns (`internal/layout/multicol_fragment.go`).

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Vertical text moves; multi-column documents can paginate differently |
| **API / CLI** | None |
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
- [x] New tests, run locally
- [ ] Full suite (CI)

---

## Related issues

- Relates to #94

---

## Follow-ups (out of scope)

- Several paragraphs in one column box still do not split.
- Inline elements beside bare text in a column box stack as separate blocks.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 8 | 601 | 51 |
| `.md` | 2 | 68 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **11** | **670** | **52** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
