package fonts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
)

const (
	woff2Signature  = "wOF2"
	woff2HeaderSize = 48

	woff2TagMask      = 0x3f
	woff2TagEscape    = 0x3f
	woff2TagSize      = 4 // explicit tag length in the table directory
	woff2VersionShift = 6
	// For glyf and loca, transform version 3 is the null transform; for every
	// other table version 0 is null. hmtx defines transform version 1.
	woff2NullTransformVersion = 3
	woff2HmtxTransformVersion = 1
	woff2MaxBase128Bytes      = 5
	woff2Base128HighBits      = 0xfe000000
	woff2Base128Mask          = 0x7f
	woff2Base128Shift         = 7
)

var (
	errWOFF2TooShort      = errors.New("fonts: woff2 file too short")
	errWOFF2BadSignature  = errors.New("fonts: woff2 bad signature")
	errWOFF2TooManyTables = errors.New("fonts: woff2 too many tables")
	errWOFF2BadDirectory  = errors.New("fonts: woff2 bad table directory")
	errWOFF2SFNTTooLarge  = errors.New("fonts: woff2 reconstructed SFNT too large")
	errWOFF2BadTable      = errors.New("fonts: woff2 table empty or too large")
	errWOFF2Transform     = errors.New("fonts: woff2 unsupported table transform")
	errWOFF2Glyf          = errors.New("fonts: woff2 malformed transformed glyf/loca")
	errWOFF2Hmtx          = errors.New("fonts: woff2 malformed transformed hmtx")
	errWOFF2Budget        = errors.New("fonts: woff2 decoded size exceeds the remaining byte budget")
	errWOFF2Length        = errors.New("fonts: woff2 brotli output length mismatch")
)

// woff2KnownTags maps the 6-bit tag index from the WOFF2 specification.
var woff2KnownTags = [woff2TagMask]string{
	"cmap", "head", "hhea", "hmtx", "maxp", "name", "OS/2", "post",
	"cvt ", "fpgm", "glyf", "loca", "prep", "CFF ", "VORG", "EBDT",
	"EBLC", "gasp", "hdmx", "kern", "LTSH", "PCLT", "VDMX", "vhea",
	"vmtx", "BASE", "GDEF", "GPOS", "GSUB", "EBSC", "JSTF", "MATH",
	"CBDT", "CBLC", "COLR", "CPAL", "SVG ", "sbix", "acnt", "avar",
	"bdat", "bloc", "bsln", "cvar", "fdsc", "feat", "fmtx", "fvar",
	"gvar", "hsty", "just", "lcar", "mort", "morx", "opbd", "prop",
	"trak", "Zapf", "Silf", "Glat", "Gloc", "Feat", "Sill",
}

// woff2Table is one WOFF2 table directory entry. storedLength is the byte
// count the table takes in the decompressed stream: transformLength for a
// transformed table, origLength otherwise.
type woff2Table struct {
	tag          string
	origLength   uint32
	storedLength uint32
	transformed  bool
}

// decodeWOFF2Header validates the fixed WOFF2 header and returns the flavor,
// table count, and compressed data size.
func decodeWOFF2Header(data []byte) (uint32, int, uint32, error) {
	if len(data) < woff2HeaderSize {
		return 0, 0, 0, errWOFF2TooShort
	}

	if string(data[0:4]) != woff2Signature {
		return 0, 0, 0, errWOFF2BadSignature
	}

	flavor := binary.BigEndian.Uint32(data[4:8])

	numTables := int(binary.BigEndian.Uint16(data[12:14]))
	if numTables <= 0 || numTables > maxTables {
		return 0, 0, 0, errWOFF2TooManyTables
	}

	totalSFNT := binary.BigEndian.Uint32(data[16:20])
	if totalSFNT == 0 || totalSFNT > maxSFNTSize {
		return 0, 0, 0, errWOFF2SFNTTooLarge
	}

	return flavor, numTables, binary.BigEndian.Uint32(data[20:24]), nil
}

// DecodeWOFF2 reconstructs a WOFF2 file into SFNT bytes. It reverses the
// glyf/loca transform and the hmtx transform, and rewrites CFF (OTTO)
// outlines as TrueType outlines. Font collections are rejected.
func DecodeWOFF2(data []byte) ([]byte, error) {
	sfnt, _, err := DecodeWOFF2Budget(data, maxSFNTSize)

	return sfnt, err
}

// DecodeWOFF2Budget is DecodeWOFF2 with a cap of budget bytes on both the
// decompressed table stream and the reconstructed SFNT. used is the larger of
// the two sizes that were produced, and is set on late failures too, so a
// caller can charge rejected files against a shared budget.
func DecodeWOFF2Budget(data []byte, budget int) (sfnt []byte, used int, err error) {
	flavor, numTables, compressedSize, err := decodeWOFF2Header(data)
	if err != nil {
		return nil, 0, err
	}

	tables, dataOff, err := parseWOFF2Directory(data, numTables)
	if err != nil {
		return nil, 0, err
	}

	if int64(compressedSize) > int64(len(data)-dataOff) {
		return nil, 0, errWOFF2TooShort
	}

	var want uint64
	for _, table := range tables {
		want += uint64(table.storedLength)
	}

	if want > maxSFNTSize {
		return nil, 0, errWOFF2SFNTTooLarge
	}

	if budget < 0 || want > uint64(budget) {
		return nil, 0, errWOFF2Budget
	}

	used = int(want)

	plain, err := decompressWOFF2(data[dataOff:dataOff+int(compressedSize)], want)
	if err != nil {
		return nil, used, err
	}

	parts := splitWOFF2Tables(plain, tables)

	if err := reverseWOFF2Transforms(tables, parts); err != nil {
		return nil, used, err
	}

	if flavor == ottoFlavor {
		tables, parts, err = convertCFFTables(tables, parts)
		if err != nil {
			return nil, used, err
		}

		flavor = cffSfntVersion
	}

	sfnt, err = assembleWOFF2SFNT(flavor, tables, parts)
	if err != nil {
		return nil, used, err
	}

	used = max(used, len(sfnt))
	if len(sfnt) > budget {
		return nil, used, errWOFF2Budget
	}

	return sfnt, used, nil
}

// parseWOFF2Directory reads every table directory entry and returns the
// directory and the compressed-data offset.
func parseWOFF2Directory(data []byte, numTables int) ([]woff2Table, int, error) {
	tables := make([]woff2Table, 0, numTables)
	seen := make(map[string]struct{}, numTables)
	off := woff2HeaderSize

	var total uint64

	for range numTables {
		table, next, err := parseWOFF2Entry(data, off)
		if err != nil {
			return nil, 0, err
		}

		if _, dup := seen[table.tag]; dup {
			return nil, 0, errWOFF2BadDirectory
		}

		seen[table.tag] = struct{}{}
		tables = append(tables, table)
		off = next

		total += uint64(table.origLength)
		if total > maxSFNTSize {
			return nil, 0, errWOFF2SFNTTooLarge
		}
	}

	return tables, off, nil
}

// parseWOFF2Entry reads one flags byte, the tag, origLength, and the
// transformLength when the table carries a transform.
func parseWOFF2Entry(data []byte, off int) (woff2Table, int, error) {
	if off >= len(data) {
		return woff2Table{}, 0, errWOFF2TooShort
	}

	flags := data[off]
	off++

	tag, off, err := woff2Tag(data, flags, off)
	if err != nil {
		return woff2Table{}, 0, err
	}

	orig, off, err := readUIntBase128(data, off)
	if err != nil {
		return woff2Table{}, 0, err
	}

	if orig == 0 || orig > maxTableLen {
		return woff2Table{}, 0, errWOFF2BadTable
	}

	transformed, err := woff2TableTransform(tag, flags>>woff2VersionShift)
	if err != nil {
		return woff2Table{}, 0, err
	}

	stored := orig

	if transformed {
		stored, off, err = readUIntBase128(data, off)
		if err != nil {
			return woff2Table{}, 0, err
		}

		// Only the transformed loca is stored empty.
		if stored > maxTableLen || (stored == 0) != (tag == "loca") {
			return woff2Table{}, 0, errWOFF2BadTable
		}
	}

	return woff2Table{tag: tag, origLength: orig, storedLength: stored, transformed: transformed}, off, nil
}

// woff2TableTransform reports whether the table's version selects a transform.
// glyf and loca use version 3 as the null transform, hmtx uses version 1, and
// every other table must use version 0.
func woff2TableTransform(tag string, version byte) (bool, error) {
	switch tag {
	case "glyf", "loca":
		// Version 0 is the transform; 1 and 2 are reserved.
		if version != 0 && version != woff2NullTransformVersion {
			return false, errWOFF2Transform
		}

		return version == 0, nil
	case "hmtx":
		if version != 0 && version != woff2HmtxTransformVersion {
			return false, errWOFF2BadDirectory
		}

		return version != 0, nil
	default:
		if version != 0 {
			return false, errWOFF2BadDirectory
		}

		return false, nil
	}
}

// woff2Tag resolves the known-tag index or reads the explicit 4-byte tag.
func woff2Tag(data []byte, flags byte, off int) (string, int, error) {
	idx := flags & woff2TagMask
	if idx != woff2TagEscape {
		return woff2KnownTags[idx], off, nil
	}

	if off+woff2TagSize > len(data) {
		return "", 0, errWOFF2TooShort
	}

	return string(data[off : off+woff2TagSize]), off + woff2TagSize, nil
}

// readUIntBase128 decodes the WOFF2 variable-length unsigned integer.
func readUIntBase128(data []byte, off int) (uint32, int, error) {
	var value uint32

	for idx := range woff2MaxBase128Bytes {
		if off+idx >= len(data) {
			return 0, 0, errWOFF2TooShort
		}

		current := data[off+idx]
		if idx == 0 && current == 0x80 {
			return 0, 0, errWOFF2BadDirectory
		}

		if value&woff2Base128HighBits != 0 {
			return 0, 0, errWOFF2BadDirectory
		}

		value = value<<woff2Base128Shift | uint32(current&woff2Base128Mask)

		if current&0x80 == 0 {
			return value, off + idx + 1, nil
		}
	}

	return 0, 0, errWOFF2BadDirectory
}

// decompressWOFF2 Brotli-decodes the table block, capping the output at the
// declared original table sizes.
func decompressWOFF2(compressed []byte, want uint64) ([]byte, error) {
	reader := brotli.NewReader(bytes.NewReader(compressed))
	limited := io.LimitReader(reader, int64(want)+1) //nolint:gosec // want is capped by maxSFNTSize

	plain, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("fonts: woff2 brotli: %w", err)
	}

	if uint64(len(plain)) != want {
		return nil, errWOFF2Length
	}

	return plain, nil
}

// splitWOFF2Tables cuts the decompressed block into tables in directory order.
func splitWOFF2Tables(plain []byte, tables []woff2Table) [][]byte {
	parts := make([][]byte, len(tables))
	off := 0

	for i, table := range tables {
		end := off + int(table.storedLength)
		parts[i] = plain[off:end:end]
		off = end
	}

	return parts
}
