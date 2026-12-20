## Summary

- Add `tools/benchmarks`: a parse benchmark and memory probe for `css.Parse`, plus a script that runs it against Lightning CSS on identical bytes. Results and a profile are in `documentation/benchmarks.md`.
- Use the profile to speed up selector parsing in `internal/css`: Bootstrap 4.6.2 parses 29% faster with 49% fewer allocations (3.51 ms to 2.51 ms, back-to-back A/B against master); the other fixtures gain 20% to 26%. blinkless now matches Lightning CSS on that file (2.39 ms against 2.51 ms) and is ahead on the rest.

---

## Motivation / context

- Lightning CSS is the best-known fast CSS parser, and we had no like-for-like number. blinkless only needs the parsing half to compare, since it has no minifier.
- The first comparison showed blinkless losing on Bootstrap 4 (1.47x slower) while winning on most other files. The profile pointed at selector tokenizing, struct copying and byte-by-byte scanners.
- Plans: none. Issues: see **Related issues**.

---

## Changes

### tools/benchmarks

- `parse_bench_test.go`: `BenchmarkParse` over every `assets/*.css` (plus any dir in `LCSS_FIXTURES`), and `TestMemProbe`, which prints time, bytes, allocations and RSS per parse for one file in a fresh process. `TestMemProbe` skips unless `PROBE_FILE` is set, so `make test` runs no benchmark.
- `assets/`: Bootstrap 4.6.2 and animate.css 4.1.1, both MIT, each with its license text and a README that states the rule for this folder (permissive licenses only, license beside the file).
- `lightningcss/run.sh` and `memprobe.rs`: clone Lightning CSS into the git-ignored `tools/benchmarks/.work/`, build our probe inside the clone, and print both parsers side by side.
- Lightning CSS is MPL-2.0, so none of its source or fixtures is committed. A Go port of its fixture generator was deleted for the same reason.

### internal/css

- `selector_parser.go`: a selector token is recorded as a range into the selector text, and a byte buffer is used only for escapes and the added `*` prefix, so verbatim tokens cost no allocation and no copy. `SelectorPart` (136 bytes) is passed by pointer through the `parseCompound*` and `append*Pseudo` helpers instead of being copied in and out of each call. `splitSelectorChainInto` lets the caller pass a scratch array.
- `has.go` (`parseSelectorCtx`): token list in a stack array; `sel.Parts` sized once from the compound count.
- `css.go`: size the `splitTopLevelCapped` result once; skip the comma split for a selector list with no comma; remove a second specificity pass in `parseSelectorListCapped`; skip plain text with a byte table in `splitTopLevelCapped`, `takeBlock`, `findBlock` and `stripComments`.

### Docs and ignore rules

- `documentation/benchmarks.md` (linked from `documentation/README.md`): method, speed, memory and property-support tables with multipliers, the profile, and what changed.
- `.gitignore`: `tools/benchmarks/.work/` and `tools/benchmarks/*.prof`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Back-to-back A/B against master: Bootstrap 4.6.2 3.51 ms to 2.51 ms (29% faster), animate.css 0.88 ms to 0.65 ms (26%), the four generated fixtures 20% to 25%. Against Lightning CSS: level on Bootstrap (2.39 ms vs 2.51 ms, within noise), 1.5x to 3.2x faster on the other five. |
| **Memory** | Bootstrap allocations 32,293 to 16,610 (49% fewer), bytes 3.01 MB to 2.47 MB. The other fixtures make 14% to 38% fewer allocations. |
| **Behavior / correctness** | None intended. Same selectors come out; the changes are sizing, copying and scanning only. The existing css, layout and golden tests pass. Old and new parsers give byte-identical parsed structures for 948 CSS sources and 6,041 adversarial selectors, `FuzzParseCSS` and `FuzzMatchSelector` ran 45 s each without a failure, and the `gowkhtmltopdf` image generator renders 70 golden fixtures and 50 CSS property demo sheets to byte-identical PNGs with the old and the new parser (see the doc). |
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
- [x] Old vs new parse output identical on 948 CSS sources and on 6,041 adversarial selectors
- [x] 70 golden fixtures and 50 CSS property demo sheets render to identical PNGs with old and new; the 50 sheets also match the PNGs already committed in `gowkhtmltopdf` (3 golden fixtures exceed the engine's size budget at full size in old and new alike, so they were compared at a lower zoom)
- [x] `go test -fuzz` for `FuzzParseCSS` and `FuzzMatchSelector`, 45 s each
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

bootstrap-4.6.2  lightning  ns_per_parse=2513637 allocs_per_parse=8473
bootstrap-4.6.2  blinkless  ns_per_parse=2389878 allocs_per_parse=16611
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

- Give each compound its `Classes` slice from one per-selector slab, and allocate `Parts` per selector list, to cut the remaining allocations (blinkless still makes about 2x Lightning CSS's on Bootstrap).
- A `tailwind.css` fixture (needs a Tailwind build) and a Lightning CSS `transform` comparison (blinkless has no minifier).

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.css` | 2 | 14404 | 0 |
| `.go` | 4 | 332 | 68 |
| `.md` | 5 | 387 | 0 |
| `.rs` | 1 | 86 | 0 |
| `.sh` | 1 | 43 | 0 |
| `.txt` | 2 | 43 | 0 |
| No extension | 1 | 5 | 0 |
| **Total** | **16** | **15300** | **68** |
