package line_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/line"
)

func TestEmit(t *testing.T) {
	t.Parallel()

	var buf w

	line.Emit(&buf, line.Warn, "object %d: %s", 1, "boom")

	if got := buf.String(); got != "warning: object 1: boom\n" {
		t.Errorf("Emit(Warn) = %q", got)
	}
}

func TestSeverityString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		sev  line.Severity
		want string
	}{
		{line.Unknown, "unknown"},
		{line.Info, "info"},
		{line.Warn, "warning"},
		{line.Error, "error"},
		{line.Severity(99), "unknown"},
	}
	for _, tc := range cases {
		if got := tc.sev.String(); got != tc.want {
			t.Errorf("Severity(%d).String() = %q, want %q", tc.sev, got, tc.want)
		}
	}
}

type w struct{ s string }

func (w *w) Write(p []byte) (int, error) {
	w.s += string(p)

	return len(p), nil
}

func (w *w) String() string { return w.s }
