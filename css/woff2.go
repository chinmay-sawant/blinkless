package css

import pdf "github.com/chinmay-sawant/blinkless/internal/fonts"

// DecodeWOFF2 reconstructs a WOFF2 file into an SFNT with TrueType outlines;
// CFF outlines are converted. It is for hosts that load font files of their
// own next to the layout engine's. Input, output and work are bounded, so it
// is safe on untrusted bytes.
func DecodeWOFF2(data []byte) ([]byte, error) {
	return pdf.DecodeWOFF2(data)
}
