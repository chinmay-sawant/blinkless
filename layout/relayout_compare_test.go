package layout_test

import (
	"reflect"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// compareDisplays pins that Relayout is a placement-for-placement replacement
// for a full Apply at the same viewport and state. Both paths run the same
// cascade over the same rule text, so the floats are identical and no
// tolerance is needed. The 0.01 tolerance in nearBox covers hand-written
// vw/vh expectations, not this comparison.
//
// The owners, the paint order, and the page-break metadata are compared too,
// so in-place work on any of them has the same gate as the operations and the
// boxes.
func compareDisplays(t *testing.T, got, want *layout.Display) {
	t.Helper()

	if got.Width != want.Width || got.Height != want.Height {
		t.Fatalf("canvas %dx%d, want %dx%d", got.Width, got.Height, want.Width, want.Height)
	}

	if len(got.Boxes) != len(want.Boxes) {
		t.Fatalf("boxes %d, want %d", len(got.Boxes), len(want.Boxes))
	}

	for i := range want.Boxes {
		if !reflect.DeepEqual(got.Boxes[i], want.Boxes[i]) {
			t.Fatalf("box %d: %+v, want %+v", i, got.Boxes[i], want.Boxes[i])
		}
	}

	if len(got.Ops) != len(want.Ops) {
		t.Fatalf("ops %d, want %d", len(got.Ops), len(want.Ops))
	}

	for i := range want.Ops {
		compareOp(t, i, &got.Ops[i], &want.Ops[i])
	}

	if !reflect.DeepEqual(got.OpOwners, want.OpOwners) {
		t.Fatalf("op owners differ from the full layout: %d entries, want %d",
			len(got.OpOwners), len(want.OpOwners))
	}

	if !reflect.DeepEqual(got.Order, want.Order) {
		t.Fatalf("paint order differs from the full layout: %v, want %v", got.Order, want.Order)
	}

	if !reflect.DeepEqual(got.ForcedBreaks, want.ForcedBreaks) {
		t.Fatalf("forced breaks %v, want %v", got.ForcedBreaks, want.ForcedBreaks)
	}

	if !reflect.DeepEqual(got.KeepTogether, want.KeepTogether) {
		t.Fatalf("keep-together ranges %v, want %v", got.KeepTogether, want.KeepTogether)
	}
}

func compareOp(t *testing.T, index int, got, want *layout.DisplayOp) {
	t.Helper()

	if got.Kind != want.Kind || got.X != want.X || got.Y != want.Y ||
		got.W != want.W || got.H != want.H || got.Text != want.Text {
		t.Fatalf("op %d: kind=%v geom=(%g,%g,%g,%g) text=%q, want kind=%v geom=(%g,%g,%g,%g) text=%q",
			index, got.Kind, got.X, got.Y, got.W, got.H, got.Text,
			want.Kind, want.X, want.Y, want.W, want.H, want.Text)
	}
}

// comparePatchedPage proves a patched page is the page a full layout gives:
// every exported operation field, the rare payloads, the owners, the paint
// order, and every box with its sticky constraint. Identities are numbered by
// each layout on its own, so operation ids compare by position and sticky ids
// by which operations share one.
func comparePatchedPage(t *testing.T, label string, got, want *layout.Display) {
	t.Helper()

	if len(got.Ops) != len(want.Ops) || len(got.Boxes) != len(want.Boxes) {
		t.Fatalf("%s: %d ops and %d boxes, want %d and %d",
			label, len(got.Ops), len(got.Boxes), len(want.Ops), len(want.Boxes))
	}

	if got.Width != want.Width || got.Height != want.Height {
		t.Fatalf("%s: canvas %dx%d, want %dx%d", label, got.Width, got.Height, want.Width, want.Height)
	}

	gotIDs, wantIDs := map[uint64]int{}, map[uint64]int{}
	toWant, toGot := map[int]int{}, map[int]int{}

	for index := range want.Ops {
		gotOp, wantOp := &got.Ops[index], &want.Ops[index]
		gotIDs[gotOp.ID], wantIDs[wantOp.ID] = index, index

		left, right := reflect.ValueOf(gotOp).Elem(), reflect.ValueOf(wantOp).Elem()
		for field := range left.NumField() {
			info := left.Type().Field(field)
			if !info.IsExported() || info.Name == "ID" || info.Name == "StickyID" || info.Name == "PositionedSeq" {
				continue
			}

			if !reflect.DeepEqual(left.Field(field).Interface(), right.Field(field).Interface()) {
				t.Fatalf("%s: op %d (%q) %s = %v, want %v",
					label, index, wantOp.Text, info.Name, left.Field(field).Interface(), right.Field(field).Interface())
			}
		}

		if same, _ := gotOp.SameExtra(wantOp); !same {
			t.Fatalf("%s: op %d (%q) carries another payload", label, index, wantOp.Text)
		}

		mapped, seen := toWant[gotOp.StickyID]
		back, seenBack := toGot[wantOp.StickyID]

		if (gotOp.StickyID == 0) != (wantOp.StickyID == 0) ||
			seen && mapped != wantOp.StickyID || seenBack && back != gotOp.StickyID {
			t.Fatalf("%s: op %d (%q) has sticky id %d, want the group of %d",
				label, index, wantOp.Text, gotOp.StickyID, wantOp.StickyID)
		}

		toWant[gotOp.StickyID], toGot[wantOp.StickyID] = wantOp.StickyID, gotOp.StickyID
	}

	if !reflect.DeepEqual(got.OpOwners, want.OpOwners) {
		t.Fatalf("%s: owners differ: %v, want %v", label, got.OpOwners, want.OpOwners)
	}

	if !reflect.DeepEqual(got.Order, want.Order) {
		t.Fatalf("%s: paint order differs: %v, want %v", label, got.Order, want.Order)
	}

	for index := range want.Boxes {
		gotBox, wantBox := got.Boxes[index], want.Boxes[index]
		if !sameOpPositions(gotBox.OperationIDs, wantBox.OperationIDs, gotIDs, wantIDs) {
			t.Fatalf("%s: box %d (%s#%s) owns other operations", label, index, wantBox.Tag, wantBox.ID)
		}

		gotBox.OperationIDs, wantBox.OperationIDs = nil, nil
		if !reflect.DeepEqual(gotBox, wantBox) {
			t.Fatalf("%s: box %d (%s#%s)\n got %+v sticky %+v\nwant %+v sticky %+v",
				label, index, wantBox.Tag, wantBox.ID, gotBox, gotBox.Sticky, wantBox, wantBox.Sticky)
		}
	}
}

func sameOpPositions(got, want []uint64, gotIDs, wantIDs map[uint64]int) bool {
	if len(got) != len(want) {
		return false
	}

	for index := range want {
		if gotIDs[got[index]] != wantIDs[want[index]] {
			return false
		}
	}

	return true
}
