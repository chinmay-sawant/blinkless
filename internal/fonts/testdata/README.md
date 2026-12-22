# WOFF2 fixtures

`fixture.ttf` is a small subset of `../assets/LiberationSans-Regular.ttf`,
renamed to "Blinkless Fixture" (Liberation is under the SIL Open Font
License 1.1, see `../assets/NOTICE`). It keeps hinting instructions and
composite glyphs.

`fixture.woff2` carries the glyf/loca transform. `fixture-hmtx.woff2` carries
the hmtx transform too. Both were written by fontTools' WOFF2 encoder.

`fixture-cff.woff2` is the same subset with its outlines rewritten as CFF
(OTTO flavor) and renamed to "Blinkless CFF", built with fontTools'
`FontBuilder` and `T2CharStringPen` from `fixture.ttf`.
