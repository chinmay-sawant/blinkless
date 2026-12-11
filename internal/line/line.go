// Package line owns the engine's log-line severity protocol. Emitters
// prefix lines with a severity marker via Emit so the formatting grammar
// lives in one place.
package line

import (
	"fmt"
	"io"
)

// Severity is the classification of one engine log line.
type Severity int

const (
	// Unknown is the zero value of Severity. The engine never emits it; a
	// zero Severity must not silently print as "info".
	Unknown Severity = iota
	// Info is a plain log line (phases, progress, diagnostics).
	Info
	// Warn is a warning line: non-fatal, conversion continues.
	Warn
	// Error is an error line: the failure was reported.
	Error
)

// String returns the canonical name of the severity level.
func (s Severity) String() string {
	switch s {
	case Info:
		return "info"
	case Warn:
		return "warning"
	case Error:
		return "error"
	case Unknown:
		return "unknown"
	default:
		return "unknown"
	}
}

// Prefix returns the formatted prefix marker for the severity level.
func (s Severity) Prefix() string {
	return s.String() + ": "
}

// Emit writes one newline-terminated log line to writer, prefixed with the
// severity marker the engine's consumers understand ("info: ",
// "warning: " or "error: ").
func Emit(writer io.Writer, sev Severity, format string, args ...any) {
	if writer == nil {
		return
	}

	prefix := sev.Prefix()
	if len(args) == 0 {
		_, _ = io.WriteString(writer, prefix)
		_, _ = io.WriteString(writer, format)
		_, _ = io.WriteString(writer, "\n")

		return
	}

	// Avoid prefix+format allocation: write prefix, then formatted message.
	_, _ = io.WriteString(writer, prefix)
	_, _ = fmt.Fprintf(writer, format+"\n", args...)
}
