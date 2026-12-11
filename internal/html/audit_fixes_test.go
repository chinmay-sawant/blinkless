package html

import (
	"strings"
	"testing"
	"time"
)

// TestFosterParentingLinear checks that foster parenting a long run of
// siblings before a table finishes fast and keeps document order.
func TestFosterParentingLinear(t *testing.T) {
	t.Parallel()

	small := mustParse(t, "<table>"+strings.Repeat("<div></div>", 3))
	body := small.FindFirst(func(n *Node) bool { return n.Name == "body" })

	if body == nil || len(body.Children) != 4 {
		t.Fatalf("small case: want 3 divs then table in body, got %v", body)
	}

	for i := 0; i < 3; i++ {
		if body.Children[i].Name != "div" {
			t.Fatalf("child %d = %q, want div", i, body.Children[i].Name)
		}
	}

	if body.Children[3].Name != "table" {
		t.Fatalf("last child = %q, want table", body.Children[3].Name)
	}

	const count = 50000

	start := time.Now()
	big := mustParse(t, "<table>"+strings.Repeat("<div></div>", count)+strings.Repeat("x", 10))

	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("foster parenting %d divs took %v", count, elapsed)
	}

	bigBody := big.FindFirst(func(n *Node) bool { return n.Name == "body" })
	if bigBody == nil || len(bigBody.Children) != count+2 {
		t.Fatalf("big case: body has %d children, want %d", len(bigBody.Children), count+2)
	}

	if last := bigBody.Children[count+1]; last.Name != "table" {
		t.Fatalf("last child = %q, want table", last.Name)
	}

	if text := bigBody.Children[count]; text.Type != TextNode || text.Text != "xxxxxxxxxx" {
		t.Fatalf("foster text = %+v, want merged text before the table", text)
	}
}

// TestWalkReachesPastDeepSubtree checks that a subtree nested at the depth cap
// does not abort the whole traversal.
func TestWalkReachesPastDeepSubtree(t *testing.T) {
	t.Parallel()

	const depth = 1100

	src := strings.Repeat("<div>", depth) + strings.Repeat("</div>", depth) +
		"<p id=late>x</p><style>a{}</style>"
	root := mustParse(t, src)

	sawLate, sawStyle := false, false

	complete := root.WalkUntil(func(n *Node) bool {
		if n.Type == ElementNode && n.Name == "p" && n.Attribute("id") == "late" {
			sawLate = true
		}

		if n.Type == ElementNode && n.Name == "style" {
			sawStyle = true
		}

		return true
	})

	if !complete || !sawLate || !sawStyle {
		t.Fatalf("walk complete=%v late=%v style=%v, want all true", complete, sawLate, sawStyle)
	}

	if root.FindFirst(func(n *Node) bool { return n.Attribute("id") == "late" }) == nil {
		t.Fatal("FindFirst did not reach the late element")
	}

	// The deepest element the parser accepts, and its text, must be visited.
	deep := mustParse(t, strings.Repeat("<div>", 5000)+"deep")
	if got := deep.TextContent(); got != "deep" {
		t.Fatalf("TextContent = %q, want deep", got)
	}

	visited := 0

	deep.Walk(func(*Node) { visited++ })

	// document, html, head, body and the divs the parser kept, plus the text.
	maxDepthSeen := 0

	var measure func(*Node, int)
	measure = func(n *Node, level int) {
		maxDepthSeen = max(maxDepthSeen, level)

		for _, c := range n.Children {
			measure(c, level+1)
		}
	}
	measure(deep, 0)

	if visited < maxDepthSeen+1 {
		t.Fatalf("Walk visited %d nodes but the tree is %d deep", visited, maxDepthSeen)
	}
}

// TestLargeDataURIAttributeSurvives checks that a roughly 100 KB data URI in
// src is kept and that the per-element cap sits above the per-value cap.
func TestLargeDataURIAttributeSurvives(t *testing.T) {
	t.Parallel()

	if maxAttributeBytesPerElement < 2*maxAttributeValueBytes {
		t.Fatalf("per-element cap %d must exceed per-value cap %d by a clear margin",
			maxAttributeBytesPerElement, maxAttributeValueBytes)
	}

	uri := "data:image/png;base64," + strings.Repeat("A", 100*1024)
	root := mustParse(t, `<img src="`+uri+`" alt="a">`)

	img := root.FindFirst(func(n *Node) bool { return n.Name == "img" })
	if img == nil {
		t.Fatal("img not parsed")
	}

	if got := img.Attribute("src"); got != uri {
		t.Fatalf("src length %d, want %d", len(got), len(uri))
	}

	if got := img.Attribute("alt"); got != "a" {
		t.Fatalf("alt = %q, want a", got)
	}
}

// TestOversizedAttributeValueTruncatedNotDropped checks that a value over the
// per-value cap is cut to the cap and the attribute still exists.
func TestOversizedAttributeValueTruncatedNotDropped(t *testing.T) {
	t.Parallel()

	root := mustParse(t, `<div title="`+strings.Repeat("v", maxAttributeValueBytes+500)+`">x</div>`)
	div := root.FindFirst(func(n *Node) bool { return n.Name == "div" })

	if div == nil {
		t.Fatal("div not parsed")
	}

	if got := len(div.Attribute("title")); got != maxAttributeValueBytes {
		t.Fatalf("title length %d, want %d", got, maxAttributeValueBytes)
	}
}

// TestActiveFormattingManyAttrsLinear checks that Noah's Ark attribute
// comparison stays fast on formatting elements carrying many attributes.
func TestActiveFormattingManyAttrsLinear(t *testing.T) {
	t.Parallel()

	var attrs strings.Builder
	for i := range 200 {
		attrs.WriteString(" a")
		attrs.WriteString(strings.Repeat("x", i%3+1))
		attrs.WriteByte(byte('0' + (i % 10)))
		attrs.WriteByte(byte('a' + (i / 10 % 26)))
		attrs.WriteString(`="v"`)
	}

	tag := "<b" + attrs.String() + ">"
	src := strings.Repeat(tag, 50) + "hi"

	start := time.Now()
	root := mustParse(t, src)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("active formatting parse took %v, expected linear", elapsed)
	}

	if !strings.Contains(root.TextContent(), "hi") {
		t.Fatal("parsed tree lost text content")
	}
}

// TestDepthCappedRawTextDoesNotLeakTextOrPopStack checks that raw-text tags
// dropped at maxElementDepth discard their raw text instead of appending it to
// the enclosing element, and leave the open element stack intact.
func TestDepthCappedRawTextDoesNotLeakTextOrPopStack(t *testing.T) {
	t.Parallel()

	// html(1) + body(2) + (maxElementDepth-2) divs reaches the depth cap.
	depth := maxElementDepth - 2
	prefix := strings.Repeat("<div>", depth)
	suffix := strings.Repeat("</div>", depth)

	for _, tag := range []string{"style", "script", "textarea", "xmp", "iframe"} {
		src := prefix + "<" + tag + ">SECRET_RAW_TEXT</" + tag + ">VISIBLE" + suffix
		root := mustParse(t, src)
		text := root.TextContent()

		if strings.Contains(text, "SECRET_RAW_TEXT") {
			t.Errorf("<%s> at depth cap leaked raw text into parent: %q", tag, text)
		}

		if !strings.Contains(text, "VISIBLE") {
			t.Errorf("<%s> at depth cap dropped following text", tag)
		}
	}

	// Also verify <template> and <table><form> at depth cap do not panic or corrupt state.
	for _, snippet := range []string{
		prefix + "<template><p>inside</p></template>AFTER" + suffix,
		prefix + "<table><form></form></table>AFTER" + suffix,
	} {
		root := mustParse(t, snippet)
		if !strings.Contains(root.TextContent(), "AFTER") {
			t.Errorf("depth-capped snippet lost trailing text")
		}
	}
}
