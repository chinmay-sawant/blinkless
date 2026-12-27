package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// An <a> with its own box is clickable over the whole box, not only its text.
func TestBoxAnchorsGetLinkAreas(t *testing.T) {
	for name, html := range map[string]string{
		"block":        `<style>a{display:block;width:200px;height:40px}</style><div><a href="https://e.com/u">Go</a></div>`,
		"flex item":    `<style>nav{display:flex}a{width:200px;height:40px}</style><nav><a href="https://e.com/u">Go</a></nav>`,
		"grid item":    `<style>nav{display:grid}a{width:200px;height:40px}</style><nav><a href="https://e.com/u">Go</a></nav>`,
		"inline-block": `<style>a{display:inline-block;width:200px;height:40px}</style><p><a href="https://e.com/u">Go</a></p>`,
		"flex box":     `<style>a{display:flex;width:200px;height:40px}</style><a href="https://e.com/u"><span>Go</span></a>`,
		"fixed":        `<style>a{position:fixed;top:0;width:200px;height:40px}</style><a href="https://e.com/u">Go</a>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, styled := overridePage(t, html)
			found := false
			for _, op := range layRetained(t, styled).Ops {
				// 200px is 150pt.
				if op.Kind == layout.DisplayOpLinkURI && op.W >= 149 && op.H >= 29 {
					found = true
				}
			}
			if !found {
				t.Fatal("no link area covering the box")
			}
		})
	}
}
