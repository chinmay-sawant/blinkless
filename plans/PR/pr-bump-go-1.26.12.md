## Summary

- Bump the module Go directive in `go.mod` from `go 1.26.0` (with `toolchain go1.26.12`) to `go 1.26.12` and update contributor and getting-started docs to match.
- Upgrade direct and indirect dependencies (`go-text/typesetting`, `tdewolff/canvas`, `golang.org/x/image`, `golang.org/x/net`, `golang.org/x/text`, `andybalholm/brotli`, and transitive packages), resolving `GO-2026-6222` in `golang.org/x/image` while keeping `TestDirectModuleAllowlist` satisfied.

---

## Motivation / context

- `go.mod` declared `go 1.26.0` while `CONTRIBUTING.md` still referenced `go1.26.4`.
- `govulncheck` reported `GO-2026-6222` (VP8L decoding memory allocation) against `golang.org/x/image@v0.43.0`, fixed in `v0.45.0` and newer.
- Direct dependencies `github.com/go-text/typesetting` and `github.com/tdewolff/canvas` had newer releases available.

---

## Changes

### Go version and documentation

- Set `go 1.26.12` in `go.mod` and drop the redundant `toolchain go1.26.12` directive.
- Update `CONTRIBUTING.md` and `documentation/getting-started.md` to state `Go 1.26.12 or newer` and remove the stale `go1.26.4` reference.
- Keep `.github/workflows/ci.yml` and `.github/workflows/release.yml` on `go-version: '1.26'` (minor channel).

### Dependencies

- Upgrade direct modules in `go.mod`:
  - `github.com/go-text/typesetting`: `v0.3.4` -> `v0.3.5`
  - `github.com/tdewolff/canvas`: `v0.0.0-20260803134256-8e86b9abb917` -> `v0.0.0-20261118111642-891200a8cf2b`
- Upgrade indirect modules in `go.mod` and `go.sum`:
  - `golang.org/x/image`: `v0.43.0` -> `v0.49.0` (fixes `GO-2026-6222`)
  - `golang.org/x/net`: `v0.64.0` -> `v0.65.0`
  - `golang.org/x/text`: `v0.44.0` -> `v0.45.0`
  - `golang.org/x/sys`: added `v0.51.0` (`// indirect`, imported by `golang.org/x/image/vector`)
  - `github.com/andybalholm/brotli`: `v1.2.7` -> `v1.3.0` (kept `// indirect` per `TestDirectModuleAllowlist`)
  - `codeberg.org/go-pdf/fpdf`: `v0.11.1` -> `v0.12.0`
  - `github.com/tdewolff/font`: `v0.0.0-20260424075104-b5eeb1e23189` -> `v0.0.0-20260822205238-d0d2f004b117`
  - `github.com/tdewolff/minify/v2`: `v2.24.13` -> `v2.24.17`
  - `github.com/tdewolff/parse/v2`: `v2.8.12` -> `v2.8.16`
  - `github.com/yuin/goldmark`: `v1.8.2` -> `v1.8.5`
  - `modernc.org/knuth`: `v0.5.5` -> `v0.6.0`

---

## Impact

| Area | Impact |
| --- | --- |
| **Performance** | No benchmark regressions observed in unit, race, or drawing-list runs. |
| **Memory** | `golang.org/x/image@v0.49.0` addresses `GO-2026-6222` (excessive VP8L allocation). |
| **Behavior / correctness** | No regressions in `make test`, `make test-race`, `make golden`, or `make fuzz-smoke`. |
| **API / CLI** | No public API changes. |
| **Dependencies** | Direct allowlist unchanged (`typesetting` + `tdewolff/canvas`); indirect packages bumped and `golang.org/x/sys@v0.51.0` added. |
| **Binary size / build time** | Neutral; `CGO_ENABLED=0 go build ./...` and WASM build succeed. |

---

## Breaking changes / migration

| Item | Migration |
| --- | --- |
| Minimum Go version bumped from `1.26.0` to `1.26.12` | Use Go 1.26.12 or newer. |

---

## Test plan

- [x] `make build`
- [x] `make test GO_TEST_FLAGS='-count=1'`
- [x] `make golden`
- [x] `make test-race`
- [x] `make lint` (`golangci-lint` host + `GOOS=js GOARCH=wasm` + `make size-check`)
- [x] `make claim-scan`
- [x] `make matrix-check`
- [x] `make mod-verify`
- [x] `make vuln` (`govulncheck ./...` reports 0 vulnerabilities in code and imported packages; 1 uncalled stdlib module finding `GO-2026-7038` fixed in `go1.27.5`)
- [x] `make fuzz-smoke FUZZ_TIME=2s`
- [x] `make wasm` and `node scripts/wasm-consumer-check.mjs`

### Commands

```sh
make build
make test GO_TEST_FLAGS='-count=1'
make golden
make test-race
make lint
make claim-scan
make matrix-check
make mod-verify
make vuln
make fuzz-smoke FUZZ_TIME=2s
make wasm && node scripts/wasm-consumer-check.mjs && make clean
GOOS=js GOARCH=wasm go test -p 2 -parallel 2 -exec="bash $(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./bindings/wasm -run '^TestConvertJSRequestBounds$' -count=1
```

Local notes:
- `make wasm-test` stopped on `fork/exec .../go_js_wasm_exec: permission denied` because the `GOTOOLCHAIN` module cache unpacks toolchain scripts read-only (`0444`); running the same JS test via `bash` and running `make wasm` + `wasm-consumer-check.mjs` passed.
- `make catalog-check` failed on 4 pre-existing `view-transition-*` rows pointing to `internal/viewtransition/catalog_test.go` in the sibling `ownframe` checkout.

---

## Screenshots / sample output

```
no visual surface changed; drawing-list tests (make golden) pass
```

---

## Related issues

- None.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`, `documentation`)
- [x] Related issues section filled (none)
- [x] Filled body committed under `plans/PR/pr-bump-go-1.26.12.md`

---

## Follow-ups (out of scope)

- Re-evaluate `GO-2026-7038` when upgrading to Go 1.27.x.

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
| `.md` | 3 | 153 | 2 |
| `.mod` | 1 | 14 | 15 |
| `.sum` | 1 | 30 | 0 |
| **Total** | **5** | **197** | **17** |
