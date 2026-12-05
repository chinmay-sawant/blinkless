# v0.1.14 - Speech and aural CSS

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS properties roadmap (Group 3: Speech and aural CSS)
> **Status:** open (0 / 19 implemented)
> **Estimated effort:** 2-3 days (1 day Blinkless parser/cascade/export + 1 day OwnFrame host planner/tab + 0.5 day validation and catalog flip)

---

## Overview

Blinkless is a pure-Go HTML and CSS layout engine whose output is `layout.DisplayList`. It has no audio output device and no text-to-speech synthesizer. The 19 CSS Speech Module Level 1 properties (`cue*`, `pause*`, `rest*`, `speak`, `speak-as`, and `voice-*`) are currently marked `unsupported` in `testdata/css/catalog/properties.json` and ignored during style cascade.

This checklist tracks implementing all 19 properties across the engine/host boundary:

- **Blinkless (engine side):** parses and validates each property against its CSS Speech Level 1 grammar, expands the three shorthands (`cue`, `pause`, `rest`) into their `-before` and `-after` longhands, resolves CSS inheritance for the nine inherited properties (`speak`, `speak-as`, `voice-balance`, `voice-family`, `voice-pitch`, `voice-range`, `voice-rate`, `voice-stress`, `voice-volume`) while keeping the ten non-inherited properties (`cue*`, `pause*`, `rest*`, `voice-duration`) local, rejects invalid declarations without overwriting earlier valid values, and exports normalized strings on `layout.Box.Declared` without changing visual paint operations.
- **OwnFrame (host side):** consumes `layout.Box.Declared` in `../ownframe/examples/blinkless-all` to build an ordered speech cue and prosody plan (combining reading order with cues, pauses, rests, speaking mode, and voice parameters), renders an inspectable readout on a new `speech` tab, and optionally exposes the speech plan to `../ownframe/internal/a11ybridge` for screen-reader or TTS hosts.

All new engine code belongs in dedicated cohesive files (`internal/layout/declared_speech.go`, `internal/layout/declared_speech_test.go`, and `layout/declared_speech_test.go`). Do not grow any of the over-limit files tracked in `scripts/file-size-allowlist.txt`.

## Executive Summary

| Seam | Responsibility | Primary files |
|------|----------------|---------------|
| Declared store & group dispatch | Add `declaredGroupSpeech = "speech"`, 19 fields on `declaredStyle`, inheritance table entries, and regenerate style interning hash | `internal/layout/declared_fields.go`, `internal/layout/declared_style.go`, `internal/layout/style_intern_gen.go` |
| Grammar, normalization & shorthands | Validate all 19 grammars, normalize whitespace/case, expand `cue`, `pause`, `rest` into `-before`/`-after` longhands | `internal/layout/declared_speech.go` |
| Display-list export | Export non-empty speech properties through `placed.go` (`declaredValues`) onto `layout.Box.Declared` with zero visual paint diff | `internal/layout/placed.go`, `layout/layout.go` |
| OwnFrame speech planner & tab | Walk `navModel` items, assemble cue/pause/rest/prosody timeline, render `speech` tab in `blinkless-all` | `../ownframe/examples/blinkless-all/speech_host.go`, `tab_speech.go`, `speech_demo.go`, `speech_test.go`, `tabs.go` |
| Catalog & gates | Flip 19 entries to `implemented`, regenerate matrix, run full verification gates | `testdata/css/catalog/properties.json`, `scripts/css-catalog-map.py` |

## Property Inventory

All 19 `upstream_syntax` values below are verified against `testdata/css/catalog/properties.json` (pinned webref revision `1f2ec8f74a80c14066b4c7d6822cee59f69fa03b`).

| # | Property | Group | Exact `upstream_syntax` | Inherits | Shorthand / notes | Blinkless seam | OwnFrame host seam |
|---|----------|-------|-------------------------|----------|-------------------|----------------|--------------------|
| 1 | `cue` | Cues | `<'cue-before'> <'cue-after'>?` | no | Shorthand for `cue-before` + `cue-after`; 1 value duplicates to both | `declared_speech.go`, `declared_style.go` | `speech_host.go` cue timeline |
| 2 | `cue-after` | Cues | `<url> <decibel>? \| none` | no | Longhand; optional `<decibel>` (e.g. `-6dB`, `+3dB`) | `declared_speech.go`, `Box.Declared` | `speech_host.go` post-element cue |
| 3 | `cue-before` | Cues | `<url> <decibel>? \| none` | no | Longhand; optional `<decibel>` | `declared_speech.go`, `Box.Declared` | `speech_host.go` pre-element cue |
| 4 | `pause` | Pauses | `<'pause-before'> <'pause-after'>?` | no | Shorthand for `pause-before` + `pause-after`; 1 value duplicates to both | `declared_speech.go`, `declared_style.go` | `speech_host.go` outer silence |
| 5 | `pause-after` | Pauses | `<time [0s,∞]> \| none \| x-weak \| weak \| medium \| strong \| x-strong` | no | Longhand; non-negative `<time>` (`s`, `ms`) or strength keyword | `declared_speech.go`, `Box.Declared` | `speech_host.go` post-cue silence |
| 6 | `pause-before` | Pauses | `<time [0s,∞]> \| none \| x-weak \| weak \| medium \| strong \| x-strong` | no | Longhand; non-negative `<time>` or strength keyword | `declared_speech.go`, `Box.Declared` | `speech_host.go` pre-cue silence |
| 7 | `rest` | Rests | `<'rest-before'> <'rest-after'>?` | no | Shorthand for `rest-before` + `rest-after`; 1 value duplicates to both | `declared_speech.go`, `declared_style.go` | `speech_host.go` inner silence |
| 8 | `rest-after` | Rests | `<time [0s,∞]> \| none \| x-weak \| weak \| medium \| strong \| x-strong` | no | Longhand; non-negative `<time>` or strength keyword | `declared_speech.go`, `Box.Declared` | `speech_host.go` post-content rest |
| 9 | `rest-before` | Rests | `<time [0s,∞]> \| none \| x-weak \| weak \| medium \| strong \| x-strong` | no | Longhand; non-negative `<time>` or strength keyword | `declared_speech.go`, `Box.Declared` | `speech_host.go` pre-content rest |
| 10 | `speak` | Speaking | `auto \| never \| always` | yes | Controls whether an element is rendered aurally | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` utterance filter |
| 11 | `speak-as` | Speaking | `normal \| spell-out \|\| digits \|\| [ literal-punctuation \| no-punctuation ]` | yes | Order-independent combination of up to 3 clauses (cannot mix `normal` with others) | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` text formatter |
| 12 | `voice-balance` | Voice | `<number> \| left \| center \| right \| leftwards \| rightwards` | yes | `<number>` clamped to `[-100, 100]` in host planner; keywords map to stereo pan | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` stereo pan readout |
| 13 | `voice-duration` | Voice | `auto \| <time [0s,∞]>` | no | Explicit non-inherited exception among `voice-*` per CSS Speech Level 1 | `declared_speech.go`, `Box.Declared` | `speech_host.go` utterance duration |
| 14 | `voice-family` | Voice | `[ <voice-family-name> \| <generic-voice> ]# \| preserve` | yes | Comma-separated list of quoted/ident names or `[<age>? <gender> <integer>?]`, or `preserve` | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` voice selector |
| 15 | `voice-pitch` | Voice | `<frequency [0Hz,∞]> && absolute \| [ [ x-low \| low \| medium \| high \| x-high ] \|\| [ <frequency [0Hz,∞]> \| <semitones> \| <percentage> ] ]` | yes | Frequency (`Hz`/`kHz`), semitones (`st`), percentage, or keyword + relative offset | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` prosody pitch |
| 16 | `voice-range` | Voice | `<frequency [0Hz,∞]> && absolute \| [ [ x-low \| low \| medium \| high \| x-high ] \|\| [ <frequency [0Hz,∞]> \| <semitones> \| <percentage> ] ]` | yes | Same grammar as `voice-pitch` for pitch-range variability | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` prosody range |
| 17 | `voice-rate` | Voice | `[ normal \| x-slow \| slow \| medium \| fast \| x-fast ] \|\| <percentage [0,∞]>` | yes | Keyword, non-negative `<percentage>`, or both in either order | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` speaking rate |
| 18 | `voice-stress` | Voice | `normal \| strong \| moderate \| none \| reduced` | yes | Single keyword controlling emphasis level | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` emphasis badge |
| 19 | `voice-volume` | Voice | `silent \| [ [ x-soft \| soft \| medium \| loud \| x-loud ] \|\| <decibel> ]` | yes | `silent`, or keyword and/or `<decibel>` in either order | `declared_speech.go`, `declaredInheritedNames` | `speech_host.go` gain readout |

---

## Phase 1: Blinkless CSS parsing, shorthand expansion, and inheritance

Wire the 19 speech and aural properties into the `declaredStyle` pipeline so every valid declaration is accepted at cascade time, normalized, expanded when shorthand, inherited when the spec requires it, and ignored when invalid.

### 1.1 Register the `speech` group in `declaredStyle`

- [ ] Add `declaredGroupSpeech = "speech"`, the 19 `declProp*` constants, and the 19 string fields (`Cue`, `CueBefore`, `CueAfter`, `Pause`, `PauseBefore`, `PauseAfter`, `Rest`, `RestBefore`, `RestAfter`, `Speak`, `SpeakAs`, `VoiceBalance`, `VoiceDuration`, `VoiceFamily`, `VoicePitch`, `VoiceRange`, `VoiceRate`, `VoiceStress`, `VoiceVolume`) to `declaredStyle` in `internal/layout/declared_fields.go`.
- [ ] Update `declaredPropCount` (61 -> 80), `buildDeclaredPropNames()`, `declaredSpeechNames()`, `declaredGroupOf()`, and `declaredField()` (`declaredSpeechField` split into small helper switches matching `declaredNavField` style) in `internal/layout/declared_fields.go`.
- [ ] Add the 9 inherited speech properties (`speak`, `speak-as`, `voice-balance`, `voice-family`, `voice-pitch`, `voice-range`, `voice-rate`, `voice-stress`, `voice-volume`) to `cachedDeclaredInheritedNames` and `declaredInheritsByDefault()` in `internal/layout/declared_fields.go`, leaving `cue*`, `pause*`, `rest*`, and `voice-duration` non-inherited.
- [ ] Regenerate `internal/layout/style_intern_gen.go` with `go run ./scripts/gen-style-intern` so `styleInternHashDeclaredStyle` hashes all 19 new `declaredStyle` fields and style interning never collides distinct speech styles.

### 1.2 Implement grammar normalizers in `internal/layout/declared_speech.go`

- [ ] Create `internal/layout/declared_speech.go` and hook `declaredGroupSpeech` into `normalizeDeclared()` in `internal/layout/declared_style.go`.
- [ ] Implement cue normalizers (`normalizeCueLonghand`, `normalizeCueShorthand`): accept `none` or `<url> [<decibel>]` where `<url>` is a valid `url(...)` token and `<decibel>` is a finite signed number ending in `dB` (case-insensitive, normalized to `dB`). Reject bare identifiers, missing units, or extra tokens.
- [ ] Implement pause/rest normalizers (`normalizePauseRestLonghand`, `normalizePauseRestShorthand`): accept `none | x-weak | weak | medium | strong | x-strong` or `<time [0s,∞]>` (`s` or `ms`, rejecting negative values like `-10ms` and unitless non-zero numbers).
- [ ] Implement speaking normalizers:
  - `speak`: `navOneKeyword` over `auto | never | always`.
  - `speak-as`: `normal` alone, or 1 to 3 non-repeating clauses from `{spell-out, digits, literal-punctuation | no-punctuation}` (rejecting `literal-punctuation no-punctuation` together or `normal` combined with any other token).
- [ ] Implement voice normalizers:
  - `voice-balance`: keyword `left | center | right | leftwards | rightwards` or any finite `<number>`.
  - `voice-duration`: `auto` or non-negative `<time>` (`s` / `ms`).
  - `voice-family`: `preserve`, or a comma-separated list of non-empty `<voice-family-name>` (quoted string or custom-ident sequence) or `<generic-voice>` (`[child | young | old]? [male | female | neutral] [<integer [1,∞]>]?`). Reject empty list items or trailing commas.
  - `voice-pitch` and `voice-range`: `<frequency [0Hz,∞]> && absolute` (either order, `Hz` or `kHz`, non-negative), or `[x-low | low | medium | high | x-high] || [<frequency [0Hz,∞]> | <semitones> | <percentage>]` where `<semitones>` ends in `st` (signed finite number) and `<percentage>` is a finite `%` (negative percentages rejected only when spec forbids them; relative offsets allow signed `st` and `%`).
  - `voice-rate`: `[normal | x-slow | slow | medium | fast | x-fast] || <percentage [0,∞]>` (reject negative percentages).
  - `voice-stress`: `navOneKeyword` over `normal | strong | moderate | none | reduced`.
  - `voice-volume`: `silent` alone, or `[x-soft | soft | medium | loud | x-loud] || <decibel>` (cannot combine `silent` with another token).

```go
// internal/layout/declared_speech.go (sketch)
func normalizeSpeechDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	switch prop {
	case declPropCue:
		return normalizeCueShorthand(text)
	case declPropCueBefore, declPropCueAfter:
		return normalizeCueLonghand(text)
	case declPropPause, declPropRest:
		return normalizePauseRestShorthand(text)
	case declPropPauseBefore, declPropPauseAfter, declPropRestBefore, declPropRestAfter:
		return normalizePauseRestLonghand(text)
	case declPropSpeak:
		return navOneKeyword(text, []string{"auto", "never", "always"})
	case declPropSpeakAs:
		return normalizeSpeakAs(text)
	case declPropVoiceBalance:
		return normalizeVoiceBalance(text)
	case declPropVoiceDuration:
		return normalizeVoiceDuration(text)
	case declPropVoiceFamily:
		return normalizeVoiceFamily(text)
	case declPropVoicePitch, declPropVoiceRange:
		return normalizeVoicePitchOrRange(text)
	case declPropVoiceRate:
		return normalizeVoiceRate(text)
	case declPropVoiceStress:
		return navOneKeyword(text, []string{"normal", "strong", "moderate", "none", "reduced"})
	case declPropVoiceVolume:
		return normalizeVoiceVolume(text)
	}

	return "", false
}
```

### 1.3 Expand shorthands (`cue`, `pause`, `rest`) and verify invalid-value fallback

- [ ] Add shorthand expansion in `applyDeclaredProps` (in `internal/layout/declared_style.go` calling a helper `applySpeechShorthand` in `internal/layout/declared_speech.go`) so:
  - `cue: <before>` sets `cue`, `cue-before = <before>`, and `cue-after = <before>`.
  - `cue: <before> <after>` sets `cue`, `cue-before = <before>`, and `cue-after = <after>`.
  - `pause` and `rest` expand identically into `pause-before`/`pause-after` and `rest-before`/`rest-after`.
  - CSS-wide keywords (`initial`, `inherit`, `unset`) on `cue`, `pause`, or `rest` propagate to both longhands and the shorthand field.
  - A later longhand declaration (e.g. `pause: 200ms; pause-after: strong`) overwrites only that longhand while keeping `pause-before: 200ms`.
- [ ] Verify that an invalid declaration on any of the 19 properties is rejected by `declaredDeclarationValueAccepted` at cascade time and never overwrites an earlier valid declaration on the same element.
- [ ] Add unit tests in `internal/layout/declared_speech_test.go` covering:
  - `TestDeclaredSpeechGrammar`: valid, normalized, and rejected inputs for all 19 properties.
  - `TestDeclaredSpeechShorthands`: 1-value duplication, 2-value split, later longhand override, and `initial`/`inherit`/`unset` on `cue`, `pause`, `rest`.
  - `TestDeclaredSpeechInheritance`: parent-to-child inheritance for the 9 inherited properties, non-inheritance for the 10 non-inherited properties (including `voice-duration`), and explicit `inherit` on a non-inherited property.
  - `TestDeclaredSpeechInvalidKeepsEarlier`: invalid second declaration preserves the earlier valid value.

```go
// internal/layout/declared_speech.go (shorthand helper sketch)
func expandSpeechPair(prop, text string) (beforeProp, afterProp, beforeVal, afterVal string, ok bool) {
	switch prop {
	case declPropCue:
		b, a, valid := splitCuePair(text)
		return declPropCueBefore, declPropCueAfter, b, a, valid
	case declPropPause:
		b, a, valid := splitPauseRestPair(text)
		return declPropPauseBefore, declPropPauseAfter, b, a, valid
	case declPropRest:
		b, a, valid := splitPauseRestPair(text)
		return declPropRestBefore, declPropRestAfter, b, a, valid
	default:
		return "", "", "", "", false
	}
}
```

---

## Phase 2: Blinkless display-list export and behavior tests

Prove that all 19 resolved speech properties reach `layout.Box.Declared` through `internal/layout/placed.go` and `layout/layout.go`, and that adding speech declarations produces zero visual geometry or paint-op changes.

### 2.1 Verify `layout.Box.Declared` export and visual invariance

- [ ] Confirm `internal/layout/placed.go` (`declaredValues(sty)`) and `layout/layout.go` (`dst.Declared = item.Declared`) automatically export all non-empty speech properties with no extra plumbing needed.
- [ ] Add `layout/declared_speech_test.go` (matching `layout/declared_read_test.go` and `layout/declared_nav_test.go`) testing end-to-end HTML+CSS rendering to `layout.DisplayList`:
  - Every one of the 19 properties appears on `boxByID(t, display, id).Declared` with its normalized value.
  - Shorthands `cue`, `pause`, `rest` export both longhands (`*-before`, `*-after`) on `Box.Declared`.
  - Inherited speech properties (`speak`, `speak-as`, `voice-balance`, `voice-family`, `voice-pitch`, `voice-range`, `voice-rate`, `voice-stress`, `voice-volume`) appear on descendant boxes; `voice-duration`, `cue*`, `pause*`, and `rest*` do not.
  - Visual invariance test: lay out identical HTML with and without speech declarations and assert identical box geometry (`X`, `Y`, `W`, `H`) and identical paint operation count/types.

```go
// layout/declared_speech_test.go (visual invariance sketch)
func TestDeclaredSpeechDoesNotChangePaintOps(t *testing.T) {
	base := renderDisplay(t, `<div id="p" style="width:200px"><p id="t">Hello</p></div>`, "")
	withSpeech := renderDisplay(t, `<div id="p" style="width:200px;voice-family:'Narrator',female;voice-rate:fast 120%;pause:250ms strong"><p id="t" style="cue:url(ping.wav) -3dB;speak-as:digits">Hello</p></div>`, "")

	if len(base.Ops) != len(withSpeech.Ops) {
		t.Fatalf("paint op count changed: base=%d speech=%d", len(base.Ops), len(withSpeech.Ops))
	}
	got := boxByID(t, withSpeech, "t").Declared
	if got["voice-rate"] != "fast 120%" || got["cue-before"] != "url(ping.wav) -3dB" || got["cue-after"] != "url(ping.wav) -3dB" {
		t.Fatalf("unexpected Declared map: %#v", got)
	}
}
```

### 2.2 Run targeted engine tests

- [ ] Run `go test ./internal/layout -run 'TestDeclaredSpeech.*' -count=1 -p 1` and confirm exit 0.
- [ ] Run `go test ./layout -run 'TestDeclaredSpeech.*' -count=1 -p 1` and confirm exit 0.

---

## Phase 3: OwnFrame speech host planner and `examples/blinkless-all` tab

Build the host-side speech planner and interactive inspection tab in the sibling OwnFrame repo (`../ownframe/examples/blinkless-all`) following the exact pattern of `tab_read.go`, `read_order.go`, `read_demo.go`, and `read_test.go`.

### 3.1 Implement host-side speech planner (`speech_host.go`)

- [ ] Create `../ownframe/examples/blinkless-all/speech_host.go` defining a `speechCueStep` / `speechPlan` struct that walks `navModel.readingSequence()` and resolves each box's `Declared` map into an ordered aural timeline:
  - Skip elements with `speak: never` (unless a descendant overrides with `speak: always`).
  - Emit pre-element steps in CSS Speech Box Model order: `pause-before` -> `cue-before` -> `rest-before` -> spoken utterance -> `rest-after` -> `cue-after` -> `pause-after`.
  - Map pause/rest strength keywords (`none`, `x-weak`, `weak`, `medium`, `strong`, `x-strong`) to deterministic millisecond durations in the readout (e.g. `0ms`, `100ms`, `200ms`, `350ms`, `500ms`, `750ms`) while preserving explicit `<time>` values.
  - Resolve prosody summary per utterance: `speak-as`, `voice-family`, `voice-rate`, `voice-pitch`, `voice-range`, `voice-stress`, `voice-volume`, `voice-balance`, and `voice-duration`.
- [ ] Optional a11y hook: add a small JSON encoder helper `speechPlanJSON(m navModel)` in `speech_host.go` so an accessibility bridge consumer (`../ownframe/internal/a11ybridge/a11ybridge.go`) can attach or inspect the speech timeline alongside the accessibility snapshot without blocking the page loop.

```go
// ../ownframe/examples/blinkless-all/speech_host.go (sketch)
type speechStep struct {
	ID       string
	Speak    string
	SpeakAs  string
	PausePre string
	CuePre   string
	RestPre  string
	RestPost string
	CuePost  string
	PausePost string
	Voice    string // compact prosody summary: family, rate, pitch, range, stress, volume, balance, duration
}

func buildSpeechPlan(m navModel) []speechStep {
	var steps []speechStep
	for _, idx := range m.readingSequence() {
		it := m.Items[idx]
		if !hasSpeechDeclared(it.Declared) {
			continue
		}
		if it.Declared["speak"] == "never" {
			continue
		}
		steps = append(steps, speechStepFromItem(it))
	}
	return steps
}
```

### 3.2 Add the `speech` tab and HTML/CSS demos (`tab_speech.go`, `speech_demo.go`)

- [ ] Create `../ownframe/examples/blinkless-all/tab_speech.go` defining `speechTab() Tab` with `ID: "speech"`, `Title: "Speech and aural"`, and examples covering all 19 properties (using `Name` and `Covers` so `speechTab().Count() == 19` and every property appears once).
- [ ] Create `../ownframe/examples/blinkless-all/speech_demo.go` with focused HTML/CSS snippets and host readout chips (`navShow(...)`) covering:
  - Cues (`cue`, `cue-before`, `cue-after`): shorthand expansion and decibel gain readout.
  - Pauses and rests (`pause`, `pause-before`, `pause-after`, `rest`, `rest-before`, `rest-after`): aural box model order (`pause-before -> cue-before -> rest-before -> content -> rest-after -> cue-after -> pause-after`).
  - Speaking (`speak`, `speak-as`): `speak: never` omission, `speak: always` override, and `speak-as: spell-out digits literal-punctuation` formatting preview.
  - Voice prosody (`voice-family`, `voice-rate`, `voice-pitch`, `voice-range`, `voice-stress`, `voice-volume`, `voice-balance`, `voice-duration`): inheritance from parent container to child box plus non-inheritance of `voice-duration`.

```html
<!-- Example snippet inside ../ownframe/examples/blinkless-all/speech_demo.go -->
<div id="sp-voice" style="voice-family:'Narrator', female; voice-rate:fast 125%; voice-pitch:high +2st; voice-range:medium 110%; voice-stress:strong; voice-volume:loud +2dB; voice-balance:left; voice-duration:2.5s">
  <div id="sp-child" style="speak-as:digits literal-punctuation">Order #402 ready.</div>
</div>
```

- [ ] Wire `speechTab()` into `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go`.

### 3.3 Add OwnFrame unit tests (`speech_test.go`)

- [ ] Create `../ownframe/examples/blinkless-all/speech_test.go` verifying:
  - `speechTab().Count() == 19` and all 19 property names are present with no duplicates.
  - `buildSpeechPlan` respects `speak: never`, orders `pause-before -> cue-before -> rest-before -> content -> rest-after -> cue-after -> pause-after`, and inherits `voice-*` (except `voice-duration`) into child utterances.
  - Every `Prop.Demo()` on `speechTab()` renders non-empty HTML containing the expected host readout chips.
- [ ] Run `go test ./examples/blinkless-all -run 'TestSpeech.*' -count=1` from `../ownframe` and confirm exit 0.

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

Validate the rendered tab headlessly and interactively, flip the 19 catalog rows, regenerate the compatibility matrix, and pass every repository gate.

### 4.1 Screenshot and manual window validation (OwnFrame)

- [ ] Run headless PNG render from `../ownframe`:
  ```bash
  go run ./examples/blinkless-all -tab speech -png speech.png
  ```
  Inspect `speech.png` to verify all 19 properties render cleanly with readable chips, no overlapping text, and matching engine/host readouts. Remove the temporary `speech.png` after inspection.
- [ ] Run interactive window validation from `../ownframe`:
  ```bash
  go run ./examples/blinkless-all -tab speech
  ```
  Verify the `Speech and aural` tab opens, displays all examples, and shows `implemented` status badges once the catalog is updated.

### 4.2 Catalog flip and matrix regeneration (Blinkless)

- [ ] Update the 19 rows in `testdata/css/catalog/properties.json` (`cue`, `cue-after`, `cue-before`, `pause`, `pause-after`, `pause-before`, `rest`, `rest-after`, `rest-before`, `speak`, `speak-as`, `voice-balance`, `voice-duration`, `voice-family`, `voice-pitch`, `voice-range`, `voice-rate`, `voice-stress`, `voice-volume`) from `"status": "unsupported"` to `"status": "implemented"`, populating `handlers`, `tests`, and accurate `limitations` (noting that Blinkless parses, cascades, and exports values on `layout.Box.Declared` for host speech/a11y synthesis with no built-in audio output).
- [ ] Regenerate the CSS compatibility matrix:
  ```bash
  python3 scripts/css-catalog-map.py --matrix
  ```

### 4.3 Full verification gates (Blinkless)

- [ ] Run `make test` and record exit 0.
- [ ] Run `make golden` and record exit 0.
- [ ] Run `make lint` (includes `size-check` against `scripts/file-size-allowlist.txt` and wasm build) and record exit 0.
- [ ] Run `make claim-scan` and record exit 0.
- [ ] Run `make catalog-check` and record exit 0.
- [ ] Run `make matrix-check` and record exit 0.

---

## Dependencies

- **Blinkless declared-style pipeline:** `internal/layout/declared_fields.go`, `internal/layout/declared_style.go`, `internal/layout/placed.go`, `layout/layout.go`, and `scripts/gen-style-intern` (`internal/layout/style_intern_gen.go`).
- **Blinkless catalog & matrix tooling:** `testdata/css/catalog/properties.json`, `scripts/css-catalog-map.py`, and Makefile gates (`make test`, `make golden`, `make lint`, `make claim-scan`, `make catalog-check`, `make matrix-check`).
- **OwnFrame host example & accessibility bridge:** `../ownframe/examples/blinkless-all/tabs.go`, `nav_model.go`, `read_order.go`, and optional `../ownframe/internal/a11ybridge/a11ybridge.go`. OwnFrame must point at the updated Blinkless module revision (via `go.mod` replace or tagged release) before running Phase 3 and Phase 4 OwnFrame checks.
