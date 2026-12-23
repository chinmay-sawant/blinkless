## Summary

Right-to-left block position and number markers, and borders inside the box for raster painters.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

- Fixed-width blocks and tables follow the containing block's direction.
- Right-to-left ordered markers are in visual order.
- New Options.InsideBorders, off by default.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Right-to-left documents change |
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
| `.go` | 14 | 271 | 35 |
| `.md` | 1 | 58 | 0 |
| **Total** | **15** | **329** | **35** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
