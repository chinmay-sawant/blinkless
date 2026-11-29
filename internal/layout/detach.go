package layout

import "strings"

// detach returns a copy of s that shares no memory with the page source.
//
// The parser hands out text, attribute values and names as slices of one large
// source string. A slice keeps that entire backing string reachable for as long
// as the slice lives. That is harmless for per-layout data, but a cache that
// outlives a page version (a shared or retained store, keyed or valued by
// document text) pins one complete old page per entry it holds. Pass any
// document-derived string through detach before storing it in such a cache.
func detach(s string) string { return strings.Clone(s) }
