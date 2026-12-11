# Benchmark baseline

`baseline.txt` is the current in-process baseline: every `Benchmark*` in
`./css`, `./internal/css`, `./internal/fonts`, `./internal/html`,
`./internal/layout`, `./internal/style` and `./layout`, 1 s each, 6 runs, with
`-benchmem`. The header lines record the commit, Go version and host.

The older snapshots under `testdata/golden/benchmarks/` measure the removed
PDF and image pipeline and are archived history.

## Compare a change with the baseline

```sh
make bench-compare
```

This re-runs the same set into `/tmp/blinkless-bench-new.txt` and prints a
`benchstat` comparison against `baseline.txt`. Run it on an idle machine and
change one thing at a time. It is slow, because the scaling benchmarks run up to 50k items 6 times each.

## Reading the result

- Absolute numbers depend on the host. Compare only against a baseline taken
  on the same machine, and re-take it (`make bench-baseline`) after a Go
  toolchain bump or a host change.
- `benchstat` prints `~` when the difference is within noise. Treat a change
  as real only when it shows a delta and a small `p` value.
- Some benchmarks are noisy on WSL2 (spread of 12 to 44% across the 6 runs):
  `RelayoutHoverOnly`, `HasDeepSubtreeMatch`, `WideTableNthChild`,
  `RelayoutPatchVarying`, `RelayoutRowPatchVisibility`. A regression under
  about 25% on those needs a second run before it counts.
- `B/op` and `allocs/op` are stable (0 to 2% spread) and are the most reliable
  regression signal.

## Scaling benchmarks

`Scale*` benchmarks (`./layout`, `./internal/css`, `./internal/html`) run the
same shape at 10x steps, for example 1k, 10k and 100k items. Read them as a
ratio: each step should cost about ten times the one before. A bigger jump
means a quadratic path came back, whatever the absolute time. `Pipeline*`
benchmarks run a whole article or dashboard page from HTML to display list.
