package layout

import "testing"

func TestListBoxFirstRow(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		selected []int
		multiple bool
		want     int
	}{
		{nil, false, 0},
		{[]int{2}, false, 0},
		{[]int{8}, false, 5},
		{[]int{1, 8}, false, 5},
		{[]int{5, 9}, true, 2},
		{[]int{1, 9}, true, 0},
	} {
		options := make([]selectOption, 12)
		for _, i := range testCase.selected {
			options[i].selected = true
		}

		if got := listBoxFirstRow(options, 4, testCase.multiple); got != testCase.want {
			t.Errorf("selected %v multiple %v: first = %d, want %d",
				testCase.selected, testCase.multiple, got, testCase.want)
		}
	}
}
