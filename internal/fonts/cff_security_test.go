package fonts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"runtime"
	"testing"
)

// cffIdx encodes a CFF INDEX with two-byte offsets.
func cffIdx(items ...[]byte) []byte {
	out := binary.BigEndian.AppendUint16(nil, uint16(len(items))) //nolint:gosec // test data
	if len(items) == 0 {
		return out
	}

	out = append(out, 2)
	offset := 1

	for _, item := range items {
		out = binary.BigEndian.AppendUint16(out, uint16(offset))
		offset += len(item)
	}

	out = binary.BigEndian.AppendUint16(out, uint16(offset))

	return append(out, bytes.Join(items, nil)...)
}

// cffInt encodes a DICT integer in the fixed five-byte form.
func cffInt(v int) []byte {
	return binary.BigEndian.AppendUint32([]byte{29}, uint32(v)) //nolint:gosec // test data
}

// buildCFF lays out a one-font CFF table. cid adds ROS, FDArray and FDSelect.
func buildCFF(glyphs, subrs [][]byte, cid bool) []byte {
	header := []byte{1, 0, 4, 4}
	name := cffIdx([]byte("T"))
	strings := cffIdx()
	gsubrs := cffIdx(subrs...)
	charStrings := cffIdx(glyphs...)

	top := func(charAt, arrayAt, selectAt int) []byte {
		dict := append(cffInt(charAt), 17)
		if !cid {
			return dict
		}

		dict = append(dict, cffInt(0)...)
		dict = append(dict, cffInt(0)...)
		dict = append(dict, cffInt(0)...)
		dict = append(dict, 12, 30)
		dict = append(append(dict, cffInt(arrayAt)...), 12, 36)

		return append(append(dict, cffInt(selectAt)...), 12, 37)
	}

	start := len(header) + len(name) + len(cffIdx(top(0, 0, 0))) + len(strings) + len(gsubrs)
	arrayAt := start + len(charStrings)
	fdArray := cffIdx([]byte{})
	fdSelect := []byte{3, 0, 1, 0, 0, 0, byte(len(glyphs) >> 8), byte(len(glyphs))} //nolint:gosec // test data

	out := bytes.Join([][]byte{
		header, name, cffIdx(top(start, arrayAt, arrayAt+len(fdArray))), strings, gsubrs, charStrings,
	}, nil)

	if cid {
		out = append(append(out, fdArray...), fdSelect...)
	}

	return out
}

// convert runs cff through the table rewrite with a two glyph head and maxp.
func convert(cff []byte) ([]woff2Table, [][]byte, error) {
	head := make([]byte, headTableMinSize)
	binary.BigEndian.PutUint16(head[18:20], 1000)
	maxp := []byte{0, 0, 0x50, 0, 0, 2}

	return convertCFFTables(
		[]woff2Table{{tag: "CFF "}, {tag: "head"}, {tag: "maxp"}},
		[][]byte{cff, head, maxp},
	)
}

// triangle is "100 100 rmoveto 200 0 rlineto 0 200 rlineto endchar".
var triangle = []byte{239, 239, 21, 247, 92, 139, 5, 139, 247, 92, 5, 14}

func TestConvertCFFCIDKeyed(t *testing.T) {
	t.Parallel()

	for _, cid := range []bool{false, true} {
		tables, parts, err := convert(buildCFF([][]byte{{14}, triangle}, nil, cid))
		if err != nil {
			t.Fatalf("cid=%v: %v", cid, err)
		}

		glyfLen := 0

		for i, table := range tables {
			if table.tag == "CFF " {
				t.Fatalf("cid=%v: CFF table survived", cid)
			}

			if table.tag == "glyf" {
				glyfLen = len(parts[i])
			}
		}

		if glyfLen == 0 {
			t.Fatalf("cid=%v: empty glyf", cid)
		}
	}
}

// A subroutine that calls the next one many times expands exponentially. The
// work budget has to stop it long before the ten level call stack would.
func TestConvertCFFSubrBomb(t *testing.T) {
	t.Parallel()

	const levels = 9

	subrs := make([][]byte, levels)
	for i := range subrs {
		// "<i+1> callgsubr" 400 times; numbers are biased by 107.
		call := []byte{byte(139 + i + 1 - 107), 29}
		subrs[i] = append(bytes.Repeat(call, 400), 11)
	}

	subrs[levels-1] = []byte{11}

	_, _, err := convert(buildCFF([][]byte{{14}, {139 - 107, 29, 14}}, subrs, false))
	if !errors.Is(err, errCFFBudget) {
		t.Fatalf("got %v, want errCFFBudget", err)
	}
}

// A glyph that draws without end is stopped by the segment cap.
func TestConvertCFFSegmentBomb(t *testing.T) {
	t.Parallel()

	line := bytes.Repeat([]byte{140, 140, 5}, 20000)
	glyph := append(append([]byte{139, 139, 21}, line...), 14)

	if _, _, err := convert(buildCFF([][]byte{{14}, glyph}, nil, false)); !errors.Is(err, errCFFBudget) {
		t.Fatalf("got %v, want errCFFBudget", err)
	}
}

func TestConvertCFFMalformed(t *testing.T) {
	t.Parallel()

	good := buildCFF([][]byte{{14}, triangle}, nil, true)
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test data

	for n := range good {
		_, _, _ = convert(good[:n])
	}

	for range 4000 {
		bad := bytes.Clone(good)
		for range 1 + rng.IntN(6) {
			bad[rng.IntN(len(bad))] = byte(rng.Uint32()) //nolint:gosec // test data
		}

		_, _, _ = convert(bad)
	}

	// Fewer charstrings than maxp glyphs, no CFF table, and CFF2.
	for _, cff := range [][]byte{buildCFF([][]byte{{14}}, nil, false), nil, {2, 0, 5, 0, 0}} {
		if _, _, err := convert(cff); err == nil {
			t.Fatalf("convert(%x) succeeded", cff)
		}
	}
}

// Truncated and corrupted WOFF2 files must fail or decode, without panics and
// without allocating far beyond the reconstructed-SFNT cap.
func TestDecodeWOFF2CFFMalformed(t *testing.T) {
	t.Parallel()

	good := readFixture(t, "fixture-cff.woff2")
	rng := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // test data
	inputs := make([][]byte, 0, len(good)+600)

	for n := 0; n < len(good); n += 7 {
		inputs = append(inputs, good[:n])
	}

	for range 600 {
		bad := bytes.Clone(good)
		for range 1 + rng.IntN(4) {
			bad[rng.IntN(len(bad))] = byte(rng.Uint32()) //nolint:gosec // test data
		}

		inputs = append(inputs, bad)
	}

	var before, after runtime.MemStats

	for i, input := range inputs {
		runtime.ReadMemStats(&before)

		sfnt, err := DecodeWOFF2(input)
		if err == nil {
			_, _ = ParseTTF(sfnt)
		}

		runtime.ReadMemStats(&after)

		if grown := after.TotalAlloc - before.TotalAlloc; grown > 4*maxSFNTSize {
			t.Fatalf("input %d allocated %d bytes", i, grown)
		}
	}
}
