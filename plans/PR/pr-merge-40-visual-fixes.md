## Summary

Combines the 40 PRs with visible layout and CSS changes into one merge: #111 to #143 and #147 to #153. The speed changes #144 to #146 are left out and stay open.

## Motivation / context

- Related: #111 #112 #113 #114 #115 #116 #117 #118 #119 #120 #121 #122 #123 #124 #125 #126 #127 #128 #129 #130 #131 #132 #133 #134 #135 #136 #137 #138 #139 #140 #141 #142 #143 #147 #148 #149 #150 #151 #152 #153 

## Changes

- One `--no-ff` merge per PR, so each contributor commit is kept.
- Conflicts were in `CHANGELOG.md`, `style.go`, `style_cascade.go`, `layout_measure.go` and `layout_flow.go`. Both sides are kept.
- Two fixes where PRs broke each other: `inline-flex` max content with out-of-flow children, and `display: revert` on `hidden` elements.

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | 40 layout and CSS changes. `color-scheme: light dark` now paints light (#120). |
| **Dependencies** | None added. No `go.mod`, Makefile or workflow change. |

## Known issue

An `inline-grid` holding only bare text shrinks to its padding (seen in the #151 example, caused with #148). Bare text in a grid was not painted before this change either.

## Test plan

- [ ] CI
- [ ] `make test`, `make lint`, `make claim-scan`, `make golden` on `master` after merge

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 124 | 6223 | 367 |
| `.md` | 43 | 5131 | 7 |
| `.txt` | 1 | 2 | 2 |
| **Total** | **168** | **11356** | **376** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
