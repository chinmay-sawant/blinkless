## Summary

Fixes for right-to-left content, hr and missing characters.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Right-to-left tables lay columns from the right and lists indent on the right.
- hr is grey with inset edges; inset and outset borders are now painted on any element.
- A character the font lacks is measured as the '?' that is painted, so lines wrap.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Right-to-left, hr, inset/outset and missing-glyph documents change |
| **API / CLI** | None |
| **Dependencies** | None |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Renderings reflow | Regenerate pinned outputs |

---

## Test plan

- [x] go test ./internal/layout ./internal/css ./internal/fonts ./layout, make lint
- [ ] Full suite (CI)

---

## Related issues

- None

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 17 | 306 | 47 |
| `.md` | 1 | 58 | 0 |
| **Total** | **18** | **364** | **47** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
