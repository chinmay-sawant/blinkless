## Summary

- Add `tools/benchmarks`: a parse benchmark and memory probe for `css.Parse`, plus a script that runs it against Lightning CSS on identical bytes. Results and a profile are in `documentation/benchmarks.md`.
- Use the profile to speed up selector parsing in `internal/css`: Bootstrap 4.6.2 parses 10% faster with 11% fewer allocations.

---

## Motivation / context

- Lightning CSS is the best-known fast CSS parser, and we had no like-for-like number. blinkless only needs the parsing half to compare, since it has no minifier.
- The first comparison showed blinkless losing on Bootstrap 4 (1.47x slower) while winning on most other files. The profile pointed at selector tokenizing.
- Plans: none. Issues: see **Related issues**.

---

## Changes

### tools/benchmarks

- `parse_bench_test.go`: `BenchmarkParse` over every `assets/*.css` (plus any dir in `LCSS_FIXTURES`), and `TestMemProbe`, which prints time, bytes, allocations and RSS per parse for one file in a fresh process. `TestMemProbe` skips unless `PROBE_FILE` is set, so `make test` runs no benchmark.
- `assets/`: Bootstrap 4.6.2 and animate.css 4.1.1, both MIT, each with its license text and a README that states the rule for this folder (permissive licenses only, license beside the file).
- `lightningcss/run.sh` and `memprobe.rs`: clone Lightning CSS into the git-ignored `tools/benchmarks/.work/`, build our probe inside the clone, and print both parsers side by side.
- Lightning CSS is MPL-2.0, so none of its source or fixtures is committed. A Go port of its fixture generator was deleted for the same reason.

### internal/css

- `selector_parser.go`: one reusable `tokenBuf` replaces a `strings.Builder` that was reset, and regrown byte by byte, for every selector token.
- `has.go` (`parseSelectorCtx`): size `sel.Parts` once from the compound count.
- `css.go` (`splitTopLevelCapped`): size the result once from a separator count.

### Docs and ignore rules

- `documentation/benchmarks.md` (linked from `documentation/README.md`): method, speed, memory and property-support tables with multipliers, the profile, and what changed.
- `.gitignore`: `tools/benchmarks/.work/` and `tools/benchmarks/*.prof`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Bootstrap 4.6.2 parse 3.97 ms to 3.57 ms. Still 1.35x slower than Lightning CSS on that file; blinkless is faster on 4 of the other 5 fixtures and ties animate.css. |
| **Memory** | Bootstrap allocations 32,293 to 28,633, bytes 3.01 MB to 2.91 MB. |
| **Behavior / correctness** | None intended. Same selectors come out; only slice and buffer sizing changed. |
| **API / CLI** | None. |
| **Dependencies** | None. Both new inputs are MIT and vendored as plain CSS files. |
| **Binary size / build time** | None for the library. Repo grows by about 300 KB of CSS inputs. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make test-quick` (no failing package)
- [x] `make lint` (exit 0; the three gosec findings in the new harness are fixed or carry a written `nolint` reason)
- [x] `make golden`
- [x] `make claim-scan`
- [x] `tools/benchmarks/lightningcss/run.sh` end to end on a fresh clone
- [ ] Full `make test` and `make test-race` (CI runs these; not run locally)

### Commands

```sh
make test-quick
make golden
go test ./tools/benchmarks -run '^$' -bench Parse -benchmem -count=5
tools/benchmarks/lightningcss/run.sh
```

---

## Screenshots / sample output

```
no visual surface changed

bootstrap-4.6.2  lightning  ns_per_parse=2602777 allocs_per_parse=8473
bootstrap-4.6.2  blinkless  ns_per_parse=3525954 allocs_per_parse=28633
```

---

## Related issues

- No tracking issue.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`, `documentation`)
- [x] Related issues filled (none exist)
- [x] Filled body committed under `plans/PR/pr-tools-benchmarks-lightningcss.md`

---

## Follow-ups (out of scope)

- Parse selectors without the intermediate token list, to remove the per-token string copies and close the rest of the Bootstrap gap.
- A `tailwind.css` fixture (needs a Tailwind build) and a Lightning CSS `transform` comparison (blinkless has no minifier).

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.css` | 2 | 14404 | 0 |
| `.go` | 4 | 177 | 14 |
| `.md` | 5 | 313 | 0 |
| `.rs` | 1 | 86 | 0 |
| `.sh` | 1 | 43 | 0 |
| `.txt` | 2 | 43 | 0 |
| No extension | 1 | 5 | 0 |
| **Total** | **16** | **15071** | **14** |
