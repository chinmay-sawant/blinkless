package fonts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func readFixture(tb testing.TB, name string) []byte {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		tb.Fatal(err)
	}

	return data
}

func TestDecodeWOFF2TransformedMatchesSource(t *testing.T) {
	t.Parallel()

	want, err := ParseTTF(readFixture(t, "fixture.ttf"))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"fixture.woff2", "fixture-hmtx.woff2"} {
		sfnt, err := DecodeWOFF2(readFixture(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		got, err := ParseTTF(sfnt)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if !bytes.Equal(got.tables["hmtx"], want.tables["hmtx"]) {
			t.Fatalf("%s: hmtx differs from the source font", name)
		}

		// \u00c0 and \u00e9 are composite glyphs.
		for _, r := range "ABCWaio\u00c0\u00e9\u00f1.0123" {
			source := want.GlyphContours(r)
			if len(source) == 0 {
				t.Fatalf("fixture has no contours for %q", r)
			}

			if !reflect.DeepEqual(got.GlyphContours(r), source) {
				t.Fatalf("%s: contours of %q differ", name, r)
			}
		}
	}
}

// woff2GlyfStream returns the decompressed transformed glyf table of a fixture.
func woff2GlyfStream(tb testing.TB, name string) []byte {
	tb.Helper()

	data := readFixture(tb, name)
	_, numTables, compressed, err := decodeWOFF2Header(data)
	if err != nil {
		tb.Fatal(err)
	}

	tables, off, err := parseWOFF2Directory(data, numTables)
	if err != nil {
		tb.Fatal(err)
	}

	var want uint64
	for _, table := range tables {
		want += uint64(table.storedLength)
	}

	plain, err := decompressWOFF2(data[off:off+int(compressed)], want)
	if err != nil {
		tb.Fatal(err)
	}

	for i, part := range splitWOFF2Tables(plain, tables) {
		if tables[i].tag == "glyf" {
			return part
		}
	}

	tb.Fatal("no glyf table")

	return nil
}

func TestDecodeWOFF2Budget(t *testing.T) {
	t.Parallel()

	data := readFixture(t, "fixture.woff2")

	sfnt, used, err := DecodeWOFF2Budget(data, maxSFNTSize)
	if err != nil || used < len(sfnt) {
		t.Fatalf("used = %d, len = %d, err = %v", used, len(sfnt), err)
	}

	if _, _, err := DecodeWOFF2Budget(data, len(sfnt)-1); !errors.Is(err, errWOFF2Budget) {
		t.Fatalf("got %v, want errWOFF2Budget", err)
	}
}

func TestDecodeWOFF2Malformed(t *testing.T) {
	t.Parallel()

	good := readFixture(t, "fixture.woff2")
	edit := func(at int, value ...byte) []byte {
		out := bytes.Clone(good)
		copy(out[at:], value)

		return out
	}

	cases := map[string][]byte{
		"empty":            nil,
		"signature only":   []byte("wOF2"),
		"truncated":        good[:len(good)/2],
		"cff flavor":       edit(4, 'O', 'T', 'T', 'O'),
		"collection":       edit(4, 't', 't', 'c', 'f'),
		"zero tables":      edit(12, 0, 0),
		"many tables":      edit(12, 0xff, 0xff),
		"huge sfnt size":   edit(16, 0xff, 0xff, 0xff, 0xff),
		"huge compressed":  edit(20, 0xff, 0xff, 0xff, 0xff),
		"short compressed": edit(20, 0, 0, 0, 1),
		"garbage brotli":   edit(len(good)-200, bytes.Repeat([]byte{0xaa}, 100)...),
	}

	for name, data := range cases {
		sfnt, err := DecodeWOFF2(data)
		if err == nil {
			if _, err = ParseTTF(sfnt); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	}

	stream := woff2GlyfStream(t, "fixture.woff2")
	for cut := range len(stream) {
		if _, err := reverseWOFF2Glyf(stream[:cut]); err == nil {
			t.Fatalf("glyf stream cut at %d accepted", cut)
		}
	}

	// Single byte damage must never panic; an error is allowed but not required.
	for at := range stream {
		for _, value := range []byte{0, 1, 0x7f, 0x80, 0xff} {
			damaged := bytes.Clone(stream)
			damaged[at] = value
			_, _ = reverseWOFF2Glyf(damaged)
		}
	}

	oversized := bytes.Clone(stream)
	binary.BigEndian.PutUint32(oversized[8:12], 0xffffffff)

	if _, err := reverseWOFF2Glyf(oversized); !errors.Is(err, errWOFF2Glyf) {
		t.Fatalf("oversized stream size: %v", err)
	}

	for _, data := range [][]byte{nil, {0}, {4}, {3}, {1, 0}} {
		if _, err := reverseWOFF2Hmtx(data, 2, []int16{1, 2}); err == nil {
			t.Fatalf("hmtx %v accepted", data)
		}
	}
}

func FuzzDecodeWOFF2(f *testing.F) {
	f.Add(readFixture(f, "fixture.woff2"))
	f.Add(readFixture(f, "fixture-hmtx.woff2"))
	f.Add([]byte("wOF2"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		if sfnt, err := DecodeWOFF2(data); err == nil {
			_, _ = ParseTTF(sfnt)
		}
	})
}

func FuzzReverseWOFF2Glyf(f *testing.F) {
	f.Add(woff2GlyfStream(f, "fixture.woff2"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		if glyf, err := reverseWOFF2Glyf(data); err == nil {
			_, _ = buildLoca(glyf.offsets, glyf.indexFormat)
		}
	})
}
