package prepare

import "testing"

func TestParseInlineSheetSharesIdenticalText(t *testing.T) {
	t.Parallel()

	const src = `.a { color: red } .b .a { margin: 2px }`

	first, err := parseInlineSheet(src)
	if err != nil {
		t.Fatal(err)
	}

	second, err := parseInlineSheet(src)
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Fatal("identical text must return the same sheet")
	}

	other, err := parseInlineSheet(`.a { color: blue }`)
	if err != nil {
		t.Fatal(err)
	}

	if other == first {
		t.Fatal("different text must not share a sheet")
	}
}
