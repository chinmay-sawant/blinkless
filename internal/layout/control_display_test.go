package layout

import "testing"

const controlDisplayPage = `<html><body><form>` +
	`<input type="submit" value="Send"><input type="text" value="typed">` +
	`<select><option>Pick</option></select><textarea>Notes</textarea></form></body></html>`

// TestControlsKeepTheirFaceUnderFlexAndGrid checks that a control with a flex
// or grid display shows its text and has the size it has as a block or an
// inline-block.
func TestControlsKeepTheirFaceUnderFlexAndGrid(t *testing.T) {
	t.Parallel()

	const controls = `input, select, textarea { height: 40px; padding: 0 24px; align-items: center; display: `

	for display, same := range map[string]string{
		"flex": "block", "grid": "block", "inline-flex": "inline-block", "inline-grid": "inline-block",
	} {
		for _, form := range []string{"", "form { display: flex; } ", "form { display: grid; } "} {
			t.Run(form+display, func(t *testing.T) {
				t.Parallel()

				got := layoutHTML(t, controlDisplayPage, sheet(t, form+controls+display+`; }`))
				want := layoutHTML(t, controlDisplayPage, sheet(t, form+controls+same+`; }`))

				for _, text := range []string{"Send", "typed", "Pick", "Notes"} {
					gotOp, wantOp := textOpWith(got, text), textOpWith(want, text)
					if gotOp == nil || wantOp == nil {
						t.Fatalf("text %q: painted %v, as %s %v", text, gotOp != nil, same, wantOp != nil)
					}

					if !near(gotOp.X, wantOp.X) || !near(gotOp.Y, wantOp.Y) {
						t.Errorf("text %q at %.2f, %.2f, as %s at %.2f, %.2f", text, gotOp.X, gotOp.Y, same, wantOp.X, wantOp.Y)
					}
				}

				for _, name := range []string{htmlInput, htmlSelect, "textarea"} {
					gotBox, wantBox := findBox(t, got, name), findBox(t, want, name)
					if !near(gotBox.w, wantBox.w) || !near(gotBox.height, wantBox.height) {
						t.Errorf("%s is %.2f by %.2f, as %s %.2f by %.2f", name, gotBox.w, gotBox.height, same, wantBox.w, wantBox.height)
					}
				}
			})
		}
	}
}

func TestHiddenControlStaysHidden(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, controlDisplayPage, sheet(t, `input { display: inline-flex; } input { display: none; }`))
	if textOpWith(res, "Send") != nil {
		t.Error("a control with display: none is painted")
	}
}

// TestButtonStaysFlexContainer checks the element that does arrange children.
func TestButtonStaysFlexContainer(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><button><span>one</span><span>two</span></button></body></html>`,
		sheet(t, `button { display: flex; flex-direction: column; }`))
	one, two := textOpWith(res, "one"), textOpWith(res, "two")

	if one == nil || two == nil || two.Y <= one.Y {
		t.Errorf("the button's children are not in a column: %+v, %+v", one, two)
	}
}
