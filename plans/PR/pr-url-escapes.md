## Summary

- `url("data:image/svg+xml;utf8,<svg width=\"20\"/>")` was cut at the first escaped quote. Addresses are now decoded when a declaration is parsed.

---

## Motivation / context

Inline SVGs are often written with escaped double quotes. As a mask, such an icon showed as a solid box, since the mask was dropped and the colour under it was not.

The cause: several readers of `url()` stop at the next quote (such as `urlFunctionTarget`, `internal/layout/background_image.go:918` on master), and none decodes.

Example:

```
.arrow {
  background: currentColor;
  mask-image: url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\"><path d=\"M0 0h20v20z\"/></svg>");
}
```

---

## Changes

### Fix

- `internal/css/url_values.go`: `plainURLs` decodes the escapes of each address and percent-encodes quotes, backslashes and line breaks, so that every later reader gets a plain address. An unquoted address no longer ends at an escaped parenthesis.
- `internal/css/values.go`: declarations go through it.

### Tests

- `internal/css/url_escapes_test.go`: quotes, parentheses, hex escapes, line breaks, lists, and values that stay as they are.
- `internal/layout/url_escapes_test.go`: an inline SVG with escaped quotes as a background and as a mask.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Values without a backslash cost one search for it. |
| **Memory** | None |
| **Behavior / correctness** | Only values with a backslash inside a `url()` change. |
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
- [x] Filled body committed under `plans/PR/pr-url-escapes.md`

---

## Follow-ups (out of scope)

- None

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
| `.go` | 4 | 191 | 4 |
| `.md` | 2 | 132 | 0 |
| **Total** | **6** | **323** | **4** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
