package layout_test

import "testing"

// TestAnchorWithoutHrefIsPlainText checks that the link color and underline come
// only to an anchor with an href, as with the a:any-link rule in browsers. A
// bare anchor used to be painted blue and underlined.
func TestAnchorWithoutHrefIsPlainText(t *testing.T) {
	t.Parallel()

	paint := func(content string) string {
		return flexItemPaint(t, "width: 200px", content)
	}

	if bare, plain := paint("<a>x</a>"), paint("<span>x</span>"); bare != plain {
		t.Errorf("bare anchor:\n%sspan:\n%s", bare, plain)
	}

	if link, plain := paint(`<a href="y">x</a>`), paint("<span>x</span>"); link == plain {
		t.Errorf("link lost its default style:\n%s", link)
	}
}
