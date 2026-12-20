// Memory and timing probe for Lightning CSS parse, run by run.sh. Written for
// blinkless (MIT). It includes benches/common/mod.rs from a fresh Lightning CSS
// clone at build time; that MPL-2.0 file is never copied into this repo.
// Usage: memprobe dump <dir> | memprobe <file.css> <n>
#[path = "../benches/common/mod.rs"]
mod common;

use lightningcss::stylesheet::{ParserOptions, StyleSheet};
use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::atomic::{AtomicUsize, Ordering::Relaxed};

struct Counting;
static TOTAL: AtomicUsize = AtomicUsize::new(0);
static COUNT: AtomicUsize = AtomicUsize::new(0);
static LIVE: AtomicUsize = AtomicUsize::new(0);
static PEAK: AtomicUsize = AtomicUsize::new(0);

unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        TOTAL.fetch_add(l.size(), Relaxed);
        COUNT.fetch_add(1, Relaxed);
        let live = LIVE.fetch_add(l.size(), Relaxed) + l.size();
        PEAK.fetch_max(live, Relaxed);
        System.alloc(l)
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        LIVE.fetch_sub(l.size(), Relaxed);
        System.dealloc(p, l)
    }
    unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
        TOTAL.fetch_add(n, Relaxed);
        COUNT.fetch_add(1, Relaxed);
        if n > l.size() {
            let live = LIVE.fetch_add(n - l.size(), Relaxed) + n - l.size();
            PEAK.fetch_max(live, Relaxed);
        } else {
            LIVE.fetch_sub(l.size() - n, Relaxed);
        }
        System.realloc(p, l, n)
    }
}
#[global_allocator]
static A: Counting = Counting;

fn status(key: &str) -> u64 {
    let s = std::fs::read_to_string("/proc/self/status").unwrap();
    for l in s.lines() {
        if let Some(r) = l.strip_prefix(key) {
            return r.trim().trim_end_matches(" kB").trim().parse().unwrap();
        }
    }
    0
}

fn main() {
    let a: Vec<String> = std::env::args().collect();
    if a[1] == "dump" {
        for f in common::stylesheet_fixtures() {
            std::fs::write(format!("{}/{}.css", a[2], f.name), f.css).unwrap();
        }
        return;
    }
    // memprobe <file> <n>: parse n times in a fresh process.
    let css = std::fs::read_to_string(&a[1]).unwrap();
    let n: usize = a[2].parse().unwrap();
    let rss0 = status("VmRSS:");
    let (t0, c0) = (TOTAL.load(Relaxed), COUNT.load(Relaxed));
    PEAK.store(LIVE.load(Relaxed), Relaxed);
    let live0 = LIVE.load(Relaxed);
    let t = std::time::Instant::now();
    for _ in 0..n {
        let s = StyleSheet::parse(&css, ParserOptions::default()).unwrap();
        std::hint::black_box(&s);
    }
    let ns = t.elapsed().as_nanos() as usize / n;
    let (t1, c1) = (TOTAL.load(Relaxed), COUNT.load(Relaxed));
    println!(
        "ns_per_parse={} bytes_per_parse={} allocs_per_parse={} peak_live_over_base={} rss_kb_before={} hwm_kb_after={}",
        ns,
        (t1 - t0) / n,
        (c1 - c0) / n,
        PEAK.load(Relaxed) - live0,
        rss0,
        status("VmHWM:")
    );
}
