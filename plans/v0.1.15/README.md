# Blinkless v0.1.15

This release follows tag `v0.1.14` and records PR #65 and PR #66.

- [Release notes](PR/release-v0.1.15.md)
- [Release preparation PR](PR/pr-release-0.1.15.md)

The frontend reports `v0.1.15` from `ENGINE_STATS.version`
(`frontend/src/data/properties.ts:9`) and includes the current CSS catalog.
The catalog page derives its displayed counts from those rows
(`frontend/src/components/Documentation.tsx:15-20,293-298`). Parallel SVG
tests take the Canvas lock used by production rasterization
(`internal/svg/raster.go:389-417`, `internal/svg/present_test.go:10-16`).
