package html

import (
	"strings"
	"testing"

	ihtml "github.com/chinmay-sawant/blinkless/internal/html"
)

func TestSetInnerHTMLRawTextParents(t *testing.T) {
	t.Parallel()

	doc, err := Parse([]byte(`<style id="s"></style><textarea id="t"></textarea><div id="d"></div>`))
	if err != nil {
		t.Fatal(err)
	}

	// Style is raw text: markup and references stay as written.
	if ok, err := doc.SetInnerHTML("s", `a &amp; <b>b</b>`); !ok || err != nil {
		t.Fatalf("SetInnerHTML(style) = %v, %v", ok, err)
	}

	style, _ := doc.Find("s")
	if style.Text != `a &amp; <b>b</b>` {
		t.Fatalf("style text = %q, want raw text", style.Text)
	}

	// Textarea is RCDATA: references decode, tags stay text.
	if ok, err := doc.SetInnerHTML("t", `a &amp; <b>b</b>`); !ok || err != nil {
		t.Fatalf("SetInnerHTML(textarea) = %v, %v", ok, err)
	}

	area, _ := doc.Find("t")
	if area.Text != `a & <b>b</b>` {
		t.Fatalf("textarea text = %q, want decoded text with literal tags", area.Text)
	}

	// An ordinary parent still parses markup.
	if ok, err := doc.SetInnerHTML("d", `<b id="x">hi</b>`); !ok || err != nil {
		t.Fatalf("SetInnerHTML(div) = %v, %v", ok, err)
	}

	if el, ok := doc.Find("x"); !ok || el.Tag != "b" {
		t.Fatalf("Find(x) = %+v, %v, want the parsed b", el, ok)
	}
}

func TestSetInnerHTMLTemplateUsesContents(t *testing.T) {
	t.Parallel()

	doc, err := Parse([]byte(`<template id="tpl"><i>old</i></template>`))
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := doc.SetInnerHTML("tpl", `<p>new</p>`); !ok || err != nil {
		t.Fatalf("SetInnerHTML(template) = %v, %v", ok, err)
	}

	if ok, err := doc.AppendHTML("tpl", `<u>more</u>`); !ok || err != nil {
		t.Fatalf("AppendHTML(template) = %v, %v", ok, err)
	}

	tpl := doc.root.FindFirst(func(n *ihtml.Node) bool { return n.Name == "template" })
	if tpl == nil {
		t.Fatal("template not found")
	}

	if len(tpl.Children) != 0 {
		t.Fatalf("template Children = %d, want 0", len(tpl.Children))
	}

	if len(tpl.Contents) != 2 || tpl.Contents[0].Name != "p" || tpl.Contents[1].Name != "u" {
		t.Fatalf("template Contents = %+v, want [p u]", tpl.Contents)
	}

	if tpl.Contents[0].Parent != tpl {
		t.Fatal("template contents lost their parent link")
	}
}

func TestSetInnerHTMLRespectsDepthCap(t *testing.T) {
	t.Parallel()

	src := strings.Repeat("<div>", 1000) + `<span id="deep"></span>` + strings.Repeat("</div>", 1000)

	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := doc.SetInnerHTML("deep", strings.Repeat("<b>", 100)); ok || err == nil {
		t.Fatalf("deep fragment under a deep parent = %v, %v, want an error", ok, err)
	}

	if ok, err := doc.AppendHTML("deep", strings.Repeat("<b>", 100)); ok || err == nil {
		t.Fatalf("AppendHTML deep fragment = %v, %v, want an error", ok, err)
	}

	if span, _ := doc.Find("deep"); span.Tag != "span" {
		t.Fatal("failed mutation must leave the tree intact")
	}

	if ok, err := doc.SetInnerHTML("deep", `<b>fine</b>`); !ok || err != nil {
		t.Fatalf("shallow fragment = %v, %v, want success", ok, err)
	}
}
