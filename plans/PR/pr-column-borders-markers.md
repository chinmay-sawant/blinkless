## Summary

Keeps borders whole at column cuts and stops wide list markers touching their text.

---

## Motivation / context

- Found while comparing sample pages after [#96](https://github.com/chinmay-sawant/blinkless/pull/96).

---

## Changes

- A flat line or dot moves whole into one column (`internal/layout/multicol_flow.go`). Cutting it copied bottom borders into two columns and rounded dots into invisible strokes.
- `listMarkerX` no longer pushes a wide marker to x=0; it hangs into the margin as in Chrome.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Column borders and wide list markers |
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
- [x] New and affected tests, run locally
- [ ] Full suite (CI)

---

## Related issues

- Relates to #96

---

## Follow-ups (out of scope)

- `<ol start>` is not honoured.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 3 | 69 | 7 |
| `.md` | 2 | 65 | 0 |
| **Total** | **5** | **134** | **7** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
