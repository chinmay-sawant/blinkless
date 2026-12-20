# Third-party benchmark inputs

These files are inputs for `tools/benchmarks`. They are kept here, outside
`testdata/golden/out` and `output/`, so `make clean` and the regeneration
scripts never touch them. Each one is MIT licensed and ships with its license.

| File | Source | License |
|------|--------|---------|
| `bootstrap-4.6.2.css` | npm `bootstrap@4.6.2`, `dist/css/bootstrap.css` | MIT, `LICENSE-bootstrap.txt` |
| `animate-4.1.1.css` | npm `animate.css@4.1.1`, `animate.css` | MIT, `LICENSE-animate.css.txt` |

Rule for this folder: add a file only if its license is MIT (or an equally
permissive license) and its license text sits next to it. Do not add Lightning
CSS source or fixtures here: Lightning CSS is MPL-2.0. `lightningcss/run.sh`
fetches it into a temp dir instead.
