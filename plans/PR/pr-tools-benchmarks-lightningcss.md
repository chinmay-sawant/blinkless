## Summary

- Add `tools/benchmarks`: a parse benchmark and memory probe for `css.Parse`, plus a script that runs it against Lightning CSS on identical bytes. Results and a profile are in `documentation/benchmarks.md`.
- Use the profile to speed up selector parsing in `internal/css`: Bootstrap 4.6.2 parses 23% faster with 24% fewer allocations (3.60 ms to 2.77 ms, back-to-back A/B against master); the other fixtures gain 14% to 25%.

---

## Motivation / context

- Lightning CSS is the best-known fast CSS parser, and we had no like-for-like number. blinkless only needs the parsing half to compare, since it has no minifier.
- The first comparison showed blinkless losing on Bootstrap 4 (1.47x slower) while winning on most other files. The profile pointed at selector tokenizing and at byte-by-byte scanners.
- Plans: none. Issues: see **Related issues**.

---

## Changes

### tools/benchmarks

- `parse_bench_test.go`: `BenchmarkParse` over every `assets/*.css` (plus any dir in `LCSS_FIXTURES`), and `TestMemProbe`, which prints time, bytes, allocations and RSS per parse for one file in a fresh process. `TestMemProbe` skips unless `PROBE_FILE` is set, so `make test` runs no benchmark.
- `assets/`: Bootstrap 4.6.2 and animate.css 4.1.1, both MIT, each with its license text and a README that states the rule for this folder (permissive licenses only, license beside the file).
- `lightningcss/run.sh` and `memprobe.rs`: clone Lightning CSS into the git-ignored `tools/benchmarks/.work/`, build our probe inside the clone, and print both parsers side by side.
- Lightning CSS is MPL-2.0, so none of its source or fixtures is committed. A Go port of its fixture generator was deleted for the same reason.

### internal/css

- `selector_parser.go`: one reusable `tokenBuf` replaces a `strings.Builder` that was reset, and regrown byte by byte, for every selector token. A token that was written verbatim is returned as a slice of the selector instead of a copy. `SelectorPart` (136 bytes) is passed by pointer through the `parseCompound*` and `append*Pseudo` helpers instead of being copied in and out of each call.
- `has.go` (`parseSelectorCtx`): size `sel.Parts` once from the compound count.
- `css.go`: size the `splitTopLevelCapped` result once; remove a second specificity pass in `parseSelectorListCapped`; skip plain text with a byte table in `splitTopLevelCapped`, `takeBlock`, `findBlock` and `stripComments`.

### Docs and ignore rules

- `documentation/benchmarks.md` (linked from `documentation/README.md`): method, speed, memory and property-support tables with multipliers, the profile, and what changed.
- `.gitignore`: `tools/benchmarks/.work/` and `tools/benchmarks/*.prof`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Back-to-back A/B against master: Bootstrap 4.6.2 3.60 ms to 2.77 ms (23% faster), animate.css 0.90 ms to 0.67 ms (25%), the four generated fixtures 14% to 19%. Still 1.14x slower than Lightning CSS on Bootstrap; 1.4x to 3x faster on the other five. |
| **Memory** | Bootstrap allocations 32,293 to 24,596, bytes 3.01 MB to 2.84 MB. |
| **Behavior / correctness** | None intended. Same selectors come out; the changes are sizing, copying and scanning only. The existing css, layout and golden tests pass, and `FuzzParseCSS` and `FuzzMatchSelector` ran 30 s each without a failure. Old and new parsers give byte-identical parsed structures for 948 CSS sources in the repo, and the `gowkhtmltopdf` image generator renders 70 golden fixtures and 50 CSS property demo sheets to byte-identical PNGs with the old and the new parser (see the doc). |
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
- [x] Old vs new parse output identical on 948 CSS sources; 70 golden fixtures and the 50 CSS property demo sheets render to identical PNGs, and the 50 match the PNGs already committed in `gowkhtmltopdf` (3 of the golden fixtures at a lower zoom, because they exceed the engine's size budget at full size, in old and new alike)
- [x] `go test -fuzz` for `FuzzParseCSS` and `FuzzMatchSelector`, 30 s each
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

bootstrap-4.6.2  lightning  ns_per_parse=2514201 allocs_per_parse=8473
bootstrap-4.6.2  blinkless  ns_per_parse=2855515 allocs_per_parse=24597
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

- Parse selectors without the intermediate token list, and give each compound one `Classes` slice sized up front, to cut the remaining allocations and close the last 1.14x Bootstrap gap.
- A `tailwind.css` fixture (needs a Tailwind build) and a Lightning CSS `transform` comparison (blinkless has no minifier).

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.css` | 2 | 14404 | 0 |
| `.go` | 4 | 279 | 61 |
| `.md` | 5 | 380 | 0 |
| `.rs` | 1 | 86 | 0 |
| `.sh` | 1 | 43 | 0 |
| `.txt` | 2 | 43 | 0 |
| No extension | 1 | 5 | 0 |
| **Total** | **16** | **15240** | **61** |
