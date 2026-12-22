package fonts

// Vertical glyph forms (OpenType `vert`). Upright vertical text takes the
// font's own shapes for brackets, commas, full stops, the long vowel mark and
// small kana, as HarfBuzz does for Chrome. Painters draw text by character
// through a face's cmap, so the forms are a second face whose cmap points the
// same characters at the substituted glyphs: PDF subsets and ToUnicode maps,
// and rasterizers, need nothing else, and text still extracts as authored.

import (
	"encoding/binary"
	"maps"
	"slices"

	ot "github.com/go-text/typesetting/font/opentype"
)

// cmap format 12 layout: the table header with one encoding record, the
// subtable header, and one group.
const (
	vertCmapRecordSize  = 12
	vertCmapHeaderSize  = 16
	vertCmapGroupSize   = 12
	vertCmapPlatform    = 3
	vertCmapUCS4Encoded = 10
	vertCmapFormat      = 12
)

// Vertical returns the face that draws f's vertical glyph forms. It is f
// itself when f has none. The result is built once and cached on f.
func (f *Font) Vertical() *Font {
	if f == nil {
		return nil
	}

	f.vertOnce.Do(func() {
		if f.vertFace == nil {
			f.vertFace = f.buildVertical(f.verticalGlyphs(""))
		}
	})

	return f.vertFace
}

// VerticalFor is Vertical with the forms of one OpenType language system,
// such as "JAN ". A script without that system uses its default one.
func (f *Font) VerticalFor(langSys string) *Font {
	base := f.Vertical()
	if langSys == "" || base == nil || f.vertRunes != nil {
		return base
	}

	if face, ok := f.vertLang.Load(langSys); ok {
		cached, _ := face.(*Font)

		return cached
	}

	face := base

	if forms := f.verticalGlyphs(langSys); !maps.Equal(forms, f.verticalGlyphs("")) {
		face = f.buildVertical(forms)
	}

	stored, _ := f.vertLang.LoadOrStore(langSys, face)
	cached, _ := stored.(*Font)

	return cached
}

// HasVerticalForm reports a character f draws differently in upright vertical
// text.
func (f *Font) HasVerticalForm(r rune) bool {
	face := f.Vertical()

	return face != nil && face.vertRunes[r]
}

func (f *Font) buildVertical(forms map[uint16]uint16) *Font {
	if len(forms) == 0 {
		return f
	}

	cmap := maps.Clone(f.cmap)
	runes := map[rune]bool{}

	for code, glyph := range f.cmap {
		if form, ok := forms[glyph]; ok {
			cmap[code] = form
			runes[rune(code)] = true //nolint:gosec // cmap keys are Unicode code points
		}
	}

	if len(runes) == 0 {
		return f
	}

	tables := make([]struct {
		tag  string
		data []byte
	}, 0, len(f.tables))

	for tag, data := range f.tables {
		if tag == "cmap" {
			data = encodeCmap12(cmap)
		}

		tables = append(tables, struct {
			tag  string
			data []byte
		}{tag, data})
	}

	data, err := buildFontFile(tables)
	if err != nil {
		return f
	}

	face, err := ParseTTF(data)
	if err != nil {
		return f
	}

	face.PostScriptName = f.PostScriptName
	face.vertRunes = runes
	face.vertFace = face

	return face
}

// verticalGlyphs maps each glyph the `vert` feature replaces to its form.
// Every script's langSys (else its default system) is read and the first lookup
// naming a glyph wins. vrt2 is left alone, as HarfBuzz leaves it.
func (f *Font) verticalGlyphs(langSys string) map[uint16]uint16 {
	if !f.hasGSUB() {
		return nil
	}

	face, ok := f.gotextFace()
	if !ok {
		return nil
	}

	gsub := &face.Font.GSUB
	tag := ot.MustNewTag("vert")

	var lookups []uint16

	add := func(index int) {
		if index < len(gsub.Features) && gsub.Features[index].Tag == tag {
			lookups = append(lookups, gsub.Features[index].LookupListIndices...)
		}
	}

	for _, script := range gsub.Scripts {
		system := script.DefaultLangSys

		for i, record := range script.LangSysRecords {
			if langSys != "" && record.Tag == ot.MustNewTag(langSys) && i < len(script.LangSys) {
				system = &script.LangSys[i]
			}
		}

		if system == nil {
			continue
		}

		for _, index := range system.FeatureIndices {
			add(int(index))
		}
	}

	// A font that lists no script for the feature still offers it.
	if len(lookups) == 0 {
		for index := range gsub.Features {
			add(index)
		}
	}

	slices.Sort(lookups)

	forms := map[uint16]uint16{}

	for _, index := range slices.Compact(lookups) {
		if int(index) >= len(gsub.Lookups) {
			continue
		}

		for _, subtable := range gsub.Lookups[index].Subtables {
			addSingleSubstitutions(forms, subtable, f.cmap, f.numGlyphs)
		}
	}

	return forms
}

// encodeCmap12 writes a cmap table of one format 12 subtable.
func encodeCmap12(cmap map[uint32]uint16) []byte {
	type group struct{ first, last, glyph uint32 }

	var groups []group

	for _, code := range slices.Sorted(maps.Keys(cmap)) {
		glyph := uint32(cmap[code])
		if n := len(groups); n > 0 && code == groups[n-1].last+1 &&
			glyph == groups[n-1].glyph+code-groups[n-1].first {
			groups[n-1].last = code

			continue
		}

		groups = append(groups, group{code, code, glyph})
	}

	length := vertCmapHeaderSize + vertCmapGroupSize*len(groups)
	out := make([]byte, 0, vertCmapRecordSize+length)
	be := binary.BigEndian

	out = be.AppendUint16(out, 0) // version
	out = be.AppendUint16(out, 1) // one record
	out = be.AppendUint16(out, vertCmapPlatform)
	out = be.AppendUint16(out, vertCmapUCS4Encoded)
	out = be.AppendUint32(out, vertCmapRecordSize)
	out = be.AppendUint16(out, vertCmapFormat)
	out = be.AppendUint16(out, 0)
	out = be.AppendUint32(out, uint32(length))      //nolint:gosec // bounded by the source cmap caps
	out = be.AppendUint32(out, 0)                   // language
	out = be.AppendUint32(out, uint32(len(groups))) //nolint:gosec // bounded by the source cmap caps

	for _, g := range groups {
		out = be.AppendUint32(out, g.first)
		out = be.AppendUint32(out, g.last)
		out = be.AppendUint32(out, g.glyph)
	}

	return out
}
