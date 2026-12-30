## Summary

- `fill="currentColor"` in an inline SVG was painted black. It now uses the element's CSS color.

---

## Motivation / context

Most icon sets are drawn with `currentColor` in attributes. The same value in a style sheet already worked, because the cascade resolves it. Attributes were copied to the serialized SVG as they are (`internal/layout/layout_svg.go:407` on master), and the canvas turns a color it does not know into black.

Example:

```
<body style="color: red"><svg ...><path fill="currentColor" d="..."/></svg>   <!-- black -->
```

---

## Changes

### Fix

- `internal/layout/svg_current_color.go`: `svgAttrValue` replaces `currentColor` in `fill`, `stroke`, `stop-color`, `flood-color` and `lighting-color` with the computed color of the element that has the attribute.
- `internal/layout/layout_svg.go`: the attribute writer calls it. The file keeps its recorded line count.

### Tests

- `layout/svg_current_color_test.go`: decodes the painted image and checks the middle pixel for eleven ways to declare the paint, and for a paint on the `svg` element itself.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One string switch per attribute of an inline SVG. |
| **Memory** | None |
| **Behavior / correctness** | Inline icons take the text color. An SVG loaded as an image has no element to take a color from and does not change. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make test`
- [x] `make lint`
- [x] `make build`
- [x] `make golden`
- [x] `make catalog-check`, `make matrix-check`
- [ ] `make claim-scan` (not needed, no documentation claim changed)
- [ ] `make test-race` (left to CI)

### Commands

```sh
make test
make golden
make lint
```

---

## Screenshots / sample output

The drawing-list tests (`make golden`) pass unchanged.

---

## Related issues

- None

---

## PR metadata checklist (author)

- [ ] Self-assigned (`--assignee @me`)
- [ ] Labels applied (`bug`)
- [x] Related issues filled with real ticket IDs (none exist)
- [x] Filled body committed under `plans/PR/pr-svg-current-color.md`

---

## Follow-ups (out of scope)

- A `currentColor` attribute on a group is resolved with the color of the group. A child with its own `color` should use that one.
- In the same way, a `<symbol>` takes the color where it is defined, not where `<use>` places it.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 3 | 115 | 1 |
| `.md` | 2 | 127 | 0 |
| **Total** | **5** | **242** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
