## Summary

- A network stylesheet could still pass a local path to the image loader through `var()` or `@property`. Both are closed.
- A float taller than its column no longer loses text.
- Inline boxes and `list-style` with `var()` now load their images.

## Changes

### Security

- Image properties need a function such as `url()`. `var()` can neither sit inside `url()` nor assemble one from pieces, and quoted text is never loaded as a URL.
- `@property` initial values from a network sheet are filtered.

### Fixes

- A relative `url()` in a custom property resolves against the sheet that uses `var()`, as Chrome does. A network sheet's own properties still resolve against that sheet.
- A tall float continues into the next column or row, with its background and border.
- Inline boxes, including `span` and `::before`, paint `background-image`.
- `list-style: var(...)` keeps the parts held in the variable.
- `content: var(...)` is expanded.
- Font warnings no longer say "object 0:".

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| A bare path such as `background-image: a.png` no longer loads | Write `url(a.png)` |
| Custom property URLs resolve where they are used | Make the URL absolute, or relative to the sheet that uses it |

## Test plan

- [x] `go build ./...`, `make test-quick`, `make golden`, `make lint`, `make claim-scan`, `make matrix-check`
- [ ] Race tests (left to CI)

## Follow-ups (out of scope)

- Pseudo-elements are always inline: `display:block`, `width` and `height` are ignored on them and `content:""` produces nothing. Fixing it means building real boxes for them.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 22 | 1227 | 189 |
| `.md` | 5 | 36 | 8 |
| **Total** | **27** | **1263** | **197** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
