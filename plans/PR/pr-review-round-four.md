## Summary

Fixes found by comparing real documents with Chrome.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Flex min-width and max-width count padding and border.
- Fixed table layout sizes columns as browsers do.
- disc, circle and square markers are reported as shapes through Op.MarkerShape().
- The -webkit-mask-box-image shorthand keeps the frame centre.
- Options.ProjectImages is now KeepProjection and covers every operation. It was never in a tagged release.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Flex, fixed tables and list markers change in many documents |
| **API / CLI** | MarkerShape() added; ProjectImages renamed to KeepProjection |
| **Dependencies** | None |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Renderings reflow | Regenerate pinned outputs |

---

## Test plan

- [x] go test ./internal/layout ./internal/css ./layout, make lint
- [ ] Full suite (CI)

---

## Related issues

- None

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 19 | 541 | 123 |
| `.md` | 1 | 60 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **21** | **602** | **124** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
