# Blinkless v0.1.15 release notes

Released 2026-12-06 after `v0.1.14`. This release includes PR #65 and PR #66.

## Website and CSS catalog

The site reports `v0.1.15` from `ENGINE_STATS.version` (`frontend/src/data/properties.ts:8-14`). It includes the current CSS catalog from `testdata/css/catalog/properties.json` (`frontend/src/data/catalog.json:1-4`). The catalog page calculates its counts from those rows (`frontend/src/components/Documentation.tsx:15-20,293-298`). The checked catalog has 785 properties: 777 implemented, 0 partial, 0 unsupported, and 8 intentionally ignored (`scripts/css-catalog-map.py:781-784`).

## SVG race fix

Production rasterization holds `canvasSem` while rewriting SVG input (`internal/svg/raster.go:389-417`). Several parallel tests called `emulatePresentation` without that lock. They now use a test helper that takes the same lock (`internal/svg/present_test.go:10-16`). This prevents those test calls from overlapping while Canvas uses shared path state. The fix changes test scheduling only; it does not change engine behavior or the public API.

## Included changes

- PR #65 updates the frontend to the `v0.1.14` release and exports the current CSS catalog.
- PR #66 serializes the direct SVG presentation rewrite calls in parallel tests.
