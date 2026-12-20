#!/usr/bin/env bash
# run.sh - compare blinkless css.Parse with Lightning CSS parse on identical bytes.
#
# Lightning CSS is MPL-2.0, so none of its source is vendored in this repo.
# This script clones it into a temp dir, adds our own memprobe.rs example,
# dumps its generated fixtures, and runs both sides. Needs git, cargo, go.
#
# Usage: tools/benchmarks/lightningcss/run.sh [work-dir]
# Default work dir is tools/benchmarks/.work, which .gitignore excludes.
set -euo pipefail

HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd -- "$HERE/../../.." && pwd)
WORK=${1:-$ROOT/tools/benchmarks/.work}
FIX=$WORK/fixtures
mkdir -p "$FIX"
WORK=$(cd "$WORK" && pwd)

[ -d "$WORK/lightningcss" ] || git clone --depth 1 https://github.com/parcel-bundler/lightningcss "$WORK/lightningcss"
mkdir -p "$WORK/lightningcss/examples"
cp "$HERE/memprobe.rs" "$WORK/lightningcss/examples/memprobe.rs"

# RUSTUP_TOOLCHAIN overrides the clone's rust-toolchain.toml pin.
export RUSTUP_TOOLCHAIN=${RUSTUP_TOOLCHAIN:-stable}
export CARGO_TARGET_DIR=$WORK/target
(cd "$WORK/lightningcss" && cargo build --release --example memprobe -j 4)
PROBE=$WORK/target/release/examples/memprobe

"$PROBE" dump "$FIX"
cp "$ROOT"/tools/benchmarks/assets/*.css "$FIX"/

(cd "$ROOT" && go test -c -o "$WORK/bench.test" ./tools/benchmarks)

printf '%-22s %-9s %s\n' fixture engine metrics
for f in "$FIX"/*.css; do
  name=$(basename "$f" .css)
  n=300
  [ "$(wc -c <"$f")" -lt 2000 ] && n=20000
  printf '%-22s %-9s %s\n' "$name" lightning "$("$PROBE" "$f" "$n")"
  printf '%-22s %-9s %s\n' "$name" blinkless \
    "$(cd "$ROOT/tools/benchmarks" && PROBE_FILE=$f PROBE_N=$n "$WORK/bench.test" -test.run MemProbe -test.v | grep ns_per)"
done
echo "work dir: $WORK"
