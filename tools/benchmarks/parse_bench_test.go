package benchmarks

// Parse benchmarks for css.Parse. They exist to compare blinkless with other
// CSS parsers (see documentation/benchmarks.md and lightningcss/run.sh).
//
// Fixtures: every .css file in assets/ (third-party, MIT, see assets/README.md)
// plus every .css file in the directory named by LCSS_FIXTURES, if set.
//
//	go test ./tools/benchmarks -run '^$' -bench Parse -benchmem
//	LCSS_FIXTURES=/some/dir go test ./tools/benchmarks -run '^$' -bench Parse -benchmem

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chinmay-sawant/blinkless/css"
)

type fixture struct {
	name string
	css  string
}

func loadFixtures(tb testing.TB) []fixture {
	tb.Helper()

	dirs := []string{"assets"}
	if extra := os.Getenv("LCSS_FIXTURES"); extra != "" {
		dirs = append(dirs, extra)
	}

	var out []fixture

	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.css"))
		for _, f := range files {
			b, err := os.ReadFile(f) //nolint:gosec // G703: f comes from a glob over the fixture dirs this tool is pointed at
			if err != nil {
				tb.Fatal(err)
			}

			out = append(out, fixture{strings.TrimSuffix(filepath.Base(f), ".css"), string(b)})
		}
	}

	return out
}

func BenchmarkParse(b *testing.B) {
	for _, f := range loadFixtures(b) {
		b.Run(f.name, func(b *testing.B) {
			if _, err := css.Parse(f.css); err != nil {
				b.Fatalf("parse %s: %v", f.name, err)
			}

			b.SetBytes(int64(len(f.css)))
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				if _, err := css.Parse(f.css); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func statusKB(key string) uint64 {
	b, _ := os.ReadFile("/proc/self/status")
	for l := range strings.SplitSeq(string(b), "\n") {
		if r, ok := strings.CutPrefix(l, key); ok {
			f := strings.Fields(r)
			v, _ := strconv.ParseUint(f[0], 10, 64)

			return v
		}
	}

	return 0
}

// TestMemProbe mirrors lightningcss/memprobe.rs: in a fresh process, parse
// PROBE_FILE PROBE_N times and print time, bytes, allocations and RSS per
// parse. Run it from a compiled test binary (go test -c) so RSS is not
// inflated by the go tool.
func TestMemProbe(t *testing.T) {
	file := os.Getenv("PROBE_FILE")
	if file == "" {
		t.Skip("set PROBE_FILE and PROBE_N")
	}

	b, err := os.ReadFile(file) //nolint:gosec // G703: PROBE_FILE is the operator-chosen input of this tool
	if err != nil {
		t.Fatal(err)
	}

	n, _ := strconv.ParseUint(os.Getenv("PROBE_N"), 10, 64)
	if n == 0 {
		t.Fatal("PROBE_N must be positive")
	}

	src := string(b)
	rss0 := statusKB("VmRSS:")

	var m0, m1 runtime.MemStats

	runtime.GC()
	runtime.ReadMemStats(&m0)

	start := time.Now()

	for range int(n) { //nolint:gosec // G115: n is a small loop count from PROBE_N
		if _, err := css.Parse(src); err != nil {
			t.Fatal(err)
		}
	}

	ns := uint64(time.Since(start).Nanoseconds()) / n //nolint:gosec // G115: elapsed time is non-negative

	runtime.ReadMemStats(&m1)
	fmt.Printf("ns_per_parse=%d bytes_per_parse=%d allocs_per_parse=%d heap_sys_kb=%d rss_kb_before=%d hwm_kb_after=%d\n",
		ns, (m1.TotalAlloc-m0.TotalAlloc)/n, (m1.Mallocs-m0.Mallocs)/n,
		m1.HeapSys/1024, rss0, statusKB("VmHWM:"))
}
