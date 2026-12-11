# fix(layout,load): cut two allocation regressions in heading keeps and css.Apply

Filled copy of [`skills/PR/PR_TEMPLATE.md`](../../skills/PR/PR_TEMPLATE.md).

- Base: `master`
- Head: `fix/heading-keeps-allocs`

---

## Summary

Two changes that landed on master made common calls allocate more. `addHeadingKeeps` built two tables for every box that has children, and `css.Apply` closed idle connections on a client that never opened one, which set up HTTP/2 each time. Both now do nothing when there is nothing to do.

---

## Motivation / context

Found by re-running the ownframe benchmarks against master and bisecting.

- `5f55612` (perf: linear heading groups) made `headingGroupEnds` build two slices on every `addHeadingKeeps` call, even for boxes with no heading. On a 1,000-row list that is about one extra allocation per row on each layout. In ownframe, a class or attribute patch went from about 140 to about 1,140 allocations.
- `dc5ba29` (harden parser, CSS, SVG, loader) made `css.Apply` call `loader.CloseIdleConnections()` on every call. On a client that never dialed, `net/http` still configures HTTP/2 on the transport, about 13 allocations and 650 ns per call, on pages with no remote stylesheets.
- Issues: none.

---

## Changes

### Layout (`internal/layout/pagebreaks.go`)
- `addHeadingKeeps` builds the group table at the first heading with operations. A box without one allocates nothing. Boxes with headings take the same linear path as before.
- Test: `TestAddHeadingKeepsNoHeadingsAllocatesNothing` fails with 2 allocations without the change.

### Loader (`internal/load/load.go`)
- `Loader` records the first dial in `dialRaw`. `CloseIdleConnections` returns at once if nothing was dialed, because nothing can be idle.
- Test: `TestCloseIdleConnectionsSkipsUnusedClient` checks the transport stays untouched (`TLSNextProto` stays nil). It fails without the change.

### Changelog
- Two entries under `Unreleased` / `Fixed`.

---

## Impact

Measured through ownframe benchmarks, Linux, `GOMAXPROCS=4`, median of 3.

| Area | Impact |
|------|--------|
| **Performance** | `css.Apply` (ownframe `RedrawStages/CSSApply`): 1,570 ns to 877 ns. Class toggle on 1,000 rows: no time change. |
| **Memory** | `CSSApply`: 31 to 18 allocs, 3,128 B to 1,712 B. Class toggle: 1,143 to 137 allocs. Attribute set: 1,140 to 134. `Resize`: 4,211 to 3,200. |
| **Behavior / correctness** | None. Same output. Idle connections are still closed whenever a connection was dialed. |
| **API / CLI** | None. |
| **Dependencies** | None. |
| **Binary size / build time** | Not measured. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [ ] `make test` (not run in full; the four touched packages below pass)
- [x] `go test ./internal/layout ./internal/load ./css ./layout`
- [x] `golangci-lint run` (v2.15.0, 0 issues) on `./internal/layout/...`, `./internal/load/...`, `./css/...`, `./layout/...`
- [x] `make golden`
- [ ] `make claim-scan` (no documentation claims changed)

### Commands

```sh
go test -count=1 ./internal/layout ./internal/load ./css ./layout
make golden
```

---

## Screenshots / sample output

No visual surface changed.

---

## Related issues

- None

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-layout-load-alloc-regressions.md`

---

## Follow-ups (out of scope)

- An overlay for the style map and a merge for the paint order would cut a class toggle on 1,000 rows by about 13%. Measured upper bounds only; not part of this PR.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 4 | 61 | 2 |
| `.md` | 2 | 127 | 0 |
| **Total** | **6** | **188** | **2** |
