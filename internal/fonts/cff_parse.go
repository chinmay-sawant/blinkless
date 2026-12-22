package fonts

import (
	"encoding/binary"
	"math"

	ps "github.com/go-text/typesetting/font/cff/interpreter"
)

// parseCFF reads the single font of a CFF version 1 table.
func parseCFF(data []byte) (*cffFont, error) {
	if len(data) < cffHeaderMin || data[0] != 1 {
		return nil, errCFF
	}

	_, off, err := cffIndex(data, int(data[2])) // Name INDEX
	if err != nil {
		return nil, err
	}

	tops, off, err := cffIndex(data, off)
	if err != nil || len(tops) != 1 {
		return nil, errCFF
	}

	_, off, err = cffIndex(data, off) // String INDEX
	if err != nil {
		return nil, err
	}

	font := &cffFont{}

	font.globalSubrs, _, err = cffIndex(data, off)
	if err != nil {
		return nil, err
	}

	top, err := parseCFFDict(tops[0], ps.TopDict)
	if err != nil {
		return nil, err
	}

	charStringsAt, ok := top.offset(cffOpCharStrings, 0, len(data))
	if !ok {
		return nil, errCFF
	}

	font.charStrings, _, err = cffIndex(data, charStringsAt)
	if err != nil {
		return nil, err
	}

	if _, cid := top.values[cffOpROS]; !cid {
		subrs, err := cffLocalSubrs(data, top)
		if err != nil {
			return nil, err
		}

		font.localSubrs = [][][]byte{subrs}

		return font, nil
	}

	if err := font.parseFontDicts(data, top); err != nil {
		return nil, err
	}

	return font, nil
}

// parseFontDicts reads the FDArray and FDSelect of a CID-keyed font.
func (f *cffFont) parseFontDicts(data []byte, top cffDict) error {
	arrayAt, okArray := top.offset(cffOpFDArray, 0, len(data))
	selectAt, okSelect := top.offset(cffOpFDSelect, 0, len(data))

	if !okArray || !okSelect {
		return errCFF
	}

	dicts, _, err := cffIndex(data, arrayAt)
	if err != nil || len(dicts) == 0 || len(dicts) > math.MaxUint8+1 {
		return errCFF
	}

	total := 0

	for _, raw := range dicts {
		dict, err := parseCFFDict(raw, ps.TopDict)
		if err != nil {
			return err
		}

		subrs, err := cffLocalSubrs(data, dict)
		if err != nil {
			return err
		}

		// Many font DICTs can name one large INDEX; bound what they expand to.
		if total += len(subrs); total > cffMaxLocalSubrs {
			return errCFF
		}

		f.localSubrs = append(f.localSubrs, subrs)
	}

	f.fdSelect, err = cffFDSelect(data[selectAt:], len(f.charStrings))

	return err
}

// cffFDSelect expands an FDSelect table (format 0 or 3) to one byte a glyph.
func cffFDSelect(data []byte, numGlyphs int) ([]byte, error) {
	out := make([]byte, numGlyphs)

	switch {
	case len(data) > numGlyphs && data[0] == 0:
		copy(out, data[1:])
	case len(data) >= 3 && data[0] == 3:
		ranges := int(binary.BigEndian.Uint16(data[1:3]))
		if len(data) < 3+ranges*3+2 {
			return nil, errCFF
		}

		filled := 0

		for i := range ranges {
			at := 3 + i*3
			first := int(binary.BigEndian.Uint16(data[at:]))
			next := int(binary.BigEndian.Uint16(data[at+3:]))

			if first != filled || next <= first || next > numGlyphs {
				return nil, errCFF
			}

			for ; filled < next; filled++ {
				out[filled] = data[at+2]
			}
		}

		if filled != numGlyphs {
			return nil, errCFF
		}
	default:
		return nil, errCFF
	}

	return out, nil
}

// cffLocalSubrs returns the local subroutines named by a font's Private DICT.
func cffLocalSubrs(data []byte, font cffDict) ([][]byte, error) {
	size, okSize := font.offset(cffOpPrivate, 0, len(data))
	at, okAt := font.offset(cffOpPrivate, 1, len(data))

	if !okSize || !okAt {
		return nil, nil //nolint:nilnil // no Private DICT means no subroutines
	}

	if size > len(data)-at {
		return nil, errCFF
	}

	private, err := parseCFFDict(data[at:at+size], ps.PrivateDict)
	if err != nil {
		return nil, err
	}

	rel, ok := private.offset(cffOpSubrs, 0, len(data)-at)
	if !ok {
		return nil, nil //nolint:nilnil // subroutines are optional
	}

	subrs, _, err := cffIndex(data, at+rel)

	return subrs, err
}

// cffIndex reads the INDEX at off and returns its items and the end offset.
func cffIndex(data []byte, off int) ([][]byte, int, error) {
	if off < 0 || off > len(data)-2 {
		return nil, 0, errCFF
	}

	count := int(binary.BigEndian.Uint16(data[off:]))
	if count == 0 {
		return nil, off + 2, nil
	}

	if off+3 > len(data) {
		return nil, 0, errCFF
	}

	offSize := int(data[off+2])
	if offSize < 1 || offSize > 4 {
		return nil, 0, errCFF
	}

	offsets := off + 3
	// Item offsets count from the byte before the item data.
	base := offsets + (count+1)*offSize - 1

	if base >= len(data) {
		return nil, 0, errCFF
	}

	items := make([][]byte, count)
	prev := 0

	for i := range count + 1 {
		value := 0
		for _, b := range data[offsets+i*offSize : offsets+(i+1)*offSize] {
			value = value<<8 | int(b)
		}

		if value < 1 || value < prev || value > len(data)-base {
			return nil, 0, errCFF
		}

		if i > 0 {
			items[i-1] = data[base+prev : base+value : base+value]
		}

		prev = value
	}

	return items, base + prev, nil
}

// cffDict maps a DICT operator to its operands.
type cffDict struct {
	context ps.Context
	values  map[int][]float64
}

func parseCFFDict(data []byte, context ps.Context) (cffDict, error) {
	dict := cffDict{context: context, values: map[int][]float64{}}

	var machine ps.Machine

	if err := machine.Run(data, nil, nil, &dict); err != nil {
		return cffDict{}, errCFF
	}

	return dict, nil
}

// Context implements ps.OperatorHandler.
func (d *cffDict) Context() ps.Context { return d.context }

// Apply implements ps.OperatorHandler.
func (d *cffDict) Apply(state *ps.Machine, op ps.Operator) error {
	key := int(op.Operator)
	if op.IsEscaped {
		key |= cffEscaped
	}

	d.values[key] = append([]float64(nil), state.ArgStack.Vals[:state.ArgStack.Top]...)
	state.ArgStack.Clear()

	return nil
}

// offset returns operand i of op as a position in [0, limit).
func (d cffDict) offset(op, i, limit int) (int, bool) {
	values := d.values[op]
	if i >= len(values) || !(values[i] >= 0 && values[i] < float64(limit)) {
		return 0, false
	}

	return int(values[i]), true
}
