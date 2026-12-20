# tools/benchmarks

Parse benchmarks for `css.Parse`, and a script that compares it with
Lightning CSS. Results and analysis: `documentation/benchmarks.md`.

| Path | What it is |
|------|------------|
| `parse_bench_test.go` | `BenchmarkParse` (every `assets/*.css`, plus `LCSS_FIXTURES`) and `TestMemProbe` |
| `assets/` | MIT-licensed third-party CSS inputs and their licenses |
| `lightningcss/run.sh` | clones Lightning CSS to a temp dir, runs both parsers on identical bytes, prints time, bytes, allocations and RSS |
| `lightningcss/memprobe.rs` | our Rust probe that `run.sh` builds inside the clone |

```
go test ./tools/benchmarks -run '^$' -bench Parse -benchmem -count=5
tools/benchmarks/lightningcss/run.sh
```

`make test` compiles this package but runs no benchmark: `TestMemProbe` skips
unless `PROBE_FILE` is set.
