## Summary

Table backgrounds, margin parity, colour and background fixes, multi-column balancing, WOFF2 (CFF and network) and the sideways writing modes.

---

## Motivation / context

- Follow-ups found while doing [#92](https://github.com/chinmay-sawant/blinkless/pull/92) and [#93](https://github.com/chinmay-sawant/blinkless/pull/93).

---

## Changes

- Tables: backgrounds on every table layer, `colspan` widths, stray table cells.
- Margins: grid items, intrinsic widths, floats, absolute centring, clip, empty inlines, clearance, mixed signs.
- Paint: colour alpha, fill colour, layered backgrounds, radius clipping, canvas fill mark, highlights.
- Fonts: WOFF2 with CFF outlines, over the network and through font paths.
- Writing modes: `sideways-rl` and `sideways-lr`.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Layout and paint change in many documents |
| **API / CLI** | Adds `css.DecodeWOFF2` and `Op.IsCanvasFill()` |
| **Dependencies** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Network WOFF2 is now fetched | Use the existing network policy to block remote fonts |

---

## Test plan

- [x] `make lint` (with size check)
- [x] `make claim-scan`
- [x] New and changed tests, run locally
- [ ] Full suite (CI)

---

## Related issues

- Relates to #93

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 92 | 3746 | 533 |
| `.md` | 10 | 117 | 28 |
| `.txt` | 1 | 2 | 3 |
| `.woff2` | 1 | Binary | Binary |
| **Total** | **104** | **3865** | **564** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
