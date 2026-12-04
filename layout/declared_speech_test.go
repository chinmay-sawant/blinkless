package layout_test

import (
	"fmt"
	"testing"
)

// TestDeclaredSpeechGrammar checks that all 19 CSS Speech Level 1 properties
// accept valid syntax, normalize cleanly, and reject invalid values.
func TestDeclaredSpeechGrammar(t *testing.T) {
	t.Parallel()

	good := map[string]string{
		"cue":            "url(in.wav) -6db url(out.wav)",
		"cue-before":     "url(chime.wav) +3db",
		"cue-after":      "none",
		"pause":          "200ms strong",
		"pause-before":   "x-weak",
		"pause-after":    "0.5s",
		"rest":           "100ms",
		"rest-before":    "medium",
		"rest-after":     "none",
		"speak":          "always",
		"speak-as":       "digits spell-out no-punctuation",
		"voice-balance":  "-50",
		"voice-duration": "1.2s",
		"voice-family":   `"Announcer", female 2`,
		"voice-pitch":    "absolute 220hz",
		"voice-range":    "high +2st",
		"voice-rate":     "120% fast",
		"voice-stress":   "strong",
		"voice-volume":   "+4db loud",
	}
	want := map[string]string{
		"cue":          "url(in.wav) -6dB url(out.wav)",
		"cue-before":   "url(chime.wav) +3dB",
		"speak-as":     "spell-out digits no-punctuation",
		"voice-pitch":  "220Hz absolute",
		"voice-rate":   "fast 120%",
		"voice-volume": "loud +4dB",
	}

	for prop, value := range good {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))

		expected := value
		if w, ok := want[prop]; ok {
			expected = w
		}

		if got := boxByID(t, display, "a").Declared[prop]; got != expected {
			t.Errorf("%s: %q declared, got %q want %q", prop, value, got, expected)
		}
	}

	bad := map[string]string{
		"cue":            "bogus",
		"cue-before":     "url() 3dB",
		"pause":          "-10ms",
		"pause-before":   "loud",
		"rest-after":     "10px",
		"speak":          "loud",
		"speak-as":       "normal digits",
		"voice-balance":  "50%",
		"voice-duration": "-1s",
		"voice-family":   "preserve, female",
		"voice-pitch":    "-50Hz absolute",
		"voice-range":    "low high",
		"voice-rate":     "-20%",
		"voice-stress":   "loud",
		"voice-volume":   "silent +3dB",
	}

	for prop, value := range bad {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))
		if got := boxByID(t, display, "a").Declared[prop]; got != "" {
			t.Errorf("%s: invalid %q was kept as %q", prop, value, got)
		}
	}
}

// TestDeclaredSpeechShorthands checks 1-value duplication, 2-value split, and
// later longhand overrides for cue, pause, and rest.
func TestDeclaredSpeechShorthands(t *testing.T) {
	t.Parallel()

	display := renderDisplay(t, `<div id="a">x</div><div id="b">y</div>`,
		`#a{pause:200ms;pause-after:strong;cue:url(a.wav) -3dB;rest:weak 50ms}`+
			`#b{pause:100ms 300ms;pause:initial}`)

	a := boxByID(t, display, "a").Declared
	if a["pause-before"] != "200ms" || a["pause-after"] != "strong" {
		t.Errorf("pause shorthand/override: before=%q after=%q", a["pause-before"], a["pause-after"])
	}

	if a["cue-before"] != "url(a.wav) -3dB" || a["cue-after"] != "url(a.wav) -3dB" {
		t.Errorf("cue 1-value dup: before=%q after=%q", a["cue-before"], a["cue-after"])
	}

	if a["rest-before"] != "weak" || a["rest-after"] != "50ms" {
		t.Errorf("rest 2-value split: before=%q after=%q", a["rest-before"], a["rest-after"])
	}

	b := boxByID(t, display, "b").Declared
	if b["pause"] != "" || b["pause-before"] != "" || b["pause-after"] != "" {
		t.Errorf("pause:initial should clear longhands, got %+v", b)
	}
}

// TestDeclaredSpeechInheritance checks the 9 inherited speech properties vs
// the 10 non-inherited ones (including voice-duration).
func TestDeclaredSpeechInheritance(t *testing.T) {
	t.Parallel()

	sheet := `#p{speak:never;speak-as:digits;voice-balance:left;voice-duration:2s;` +
		`voice-family:female;voice-pitch:high;voice-range:low;voice-rate:fast;` +
		`voice-stress:moderate;voice-volume:soft;pause:strong;rest:weak;cue:none}`
	display := renderDisplay(t, `<div id="p"><div id="c">x</div></div>`, sheet)

	child := boxByID(t, display, "c").Declared

	for _, prop := range []string{
		"speak", "speak-as", "voice-balance", "voice-family",
		"voice-pitch", "voice-range", "voice-rate", "voice-stress", "voice-volume",
	} {
		if child[prop] == "" {
			t.Errorf("%s should inherit to child", prop)
		}
	}

	for _, prop := range []string{
		"cue", "cue-before", "cue-after", "pause", "pause-before", "pause-after",
		"rest", "rest-before", "rest-after", "voice-duration",
	} {
		if child[prop] != "" {
			t.Errorf("%s should not inherit, child got %q", prop, child[prop])
		}
	}
}
