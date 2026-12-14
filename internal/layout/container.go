package layout

import (
	"context"
	"fmt"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	displayNone         = "none"
	borderBox           = "border-box"
	containerSize       = "size"
	containerInlineSize = "inline-size"
)

// findSizeContainer walks ancestors of n for the nearest size query container
// matching name (empty name = any size container). Elements without
// container-type size|inline-size are never registered, so size queries
// against name-only ancestors are rejected (no layout cycles).
func findSizeContainer(n *html.Node, name string, containers map[*html.Node]sizeContainer) (sizeContainer, bool) {
	for p := n.Parent; p != nil; p = p.Parent {
		info, ok := containers[p]
		if !ok {
			continue
		}

		if name == "" {
			return info, true
		}

		for _, nm := range strings.Fields(info.names) {
			if nm == name {
				return info, true
			}
		}
	}

	return sizeContainer{}, false
}

// measureSizeContainers walks the tree top-down and records used content-box
// inline sizes for elements with container-type: inline-size|size. Widths are
// computed without children (size containment / as-if-empty for intrinsic
// contribution), matching buildBlock's definite-width rules.
func measureSizeContainersContext(
	ctx context.Context, root *html.Node, styles map[*html.Node]*ResolvedStyle, viewportW float64,
) (map[*html.Node]sizeContainer, error) {
	out := map[*html.Node]sizeContainer{}
	visited := 0

	var walk func(n *html.Node, availW float64) error
	walk = func(node *html.Node, availW float64) error {
		visited++
		if visited&63 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: container measurement: %w", err)
			}
		}

		if node.Type != html.ElementNode {
			return nil
		}

		sty := styles[node]
		if sty == nil || sty.Display == displayNone {
			return nil
		}

		borderW := contentInlineSize(*sty, availW)
		if sty.containment().ContainerType == containerInlineSize || sty.containment().ContainerType == containerSize {
			hasBlock := sty.containment().ContainerType == containerSize
			blockSize := 0.0
			if hasBlock {
				blockSize = contentBlockSize(*sty)
			}
			out[node] = sizeContainer{
				inlineSize: borderW,
				blockSize:  blockSize,
				hasBlock:   hasBlock,
				fontSize:   sty.FontSize,
				names:      sty.containment().ContainerName,
			}
		}

		childAvail := borderW
		for _, c := range node.Children {
			if err := walk(c, childAvail); err != nil {
				return err
			}
		}

		return nil
	}
	if root == nil {
		return out, nil
	}
	if err := walk(root, viewportW); err != nil {
		return nil, err
	}

	return out, nil
}

// contentInlineSize returns the used content-box inline size (pt) for a block
// given containing-block availW, mirroring buildBlock without laying out
// children. Size-contained boxes use this definite width for @container.
//
// PT-GO-19 parked: contentInlineSize/contentBaseInlineSize intentionally
// duplicate the width-resolution logic in layout.go:resolveBlockWidth /
// resolveDefiniteWidth. Container measurement runs on unscaled style lengths
// (pt as authored) for @container, while layout.go applies engine.scalePt
// zoom scaling and resolves auto margins. Sharing a single helper would
// either couple container measurement to engine state or silently drop
// scaling, so the duplication is kept and documented here.
func contentInlineSize(sty ResolvedStyle, availW float64) float64 {
	width, definite := contentBaseInlineSize(sty, availW)
	if definite && sty.geometry().BoxSizing != borderBox {
		width += sty.HorizChrome()
	}

	if sty.geometry().MinWidth > 0 && width < sty.geometry().MinWidth {
		width = sty.geometry().MinWidth
	}

	if sty.geometry().MaxWidth >= 0 && width > sty.geometry().MaxWidth {
		width = sty.geometry().MaxWidth
	}

	contentW := width - sty.HorizChrome()
	if contentW < 0 {
		contentW = 0
	}

	return contentW
}

// contentBaseInlineSize resolves the specified width (auto → containing-block
// width minus margins) and whether the width is definite.
func contentBaseInlineSize(sty ResolvedStyle, availW float64) (float64, bool) {
	margL, margR := sty.MarginLeft, sty.MarginRight
	if sty.geometry().MarginLeftAuto {
		margL = 0
	}

	if sty.geometry().MarginRightAuto {
		margR = 0
	}

	width := availW - margL - margR
	if width < 0 {
		width = 0
	}

	switch {
	case sty.WidthPercent >= 0:
		if availW > 0 && availW < 1e12 {
			return availW * sty.WidthPercent / oneHundred, true
		}
	case sty.Width >= 0:
		return sty.Width, true
	}

	return width, false
}

// contentBlockSize returns the used content-box block size (pt) for a
// container-type: size element (size-contained: children do not contribute).
func contentBlockSize(sty ResolvedStyle) float64 {
	vertChrome := sty.PaddingTop + sty.PaddingBottom +
		borderLayoutWidth(&sty, sty.borders().BorderTop) +
		borderLayoutWidth(&sty, sty.borders().BorderBottom)

	h := 0.0
	if sty.Height >= 0 {
		h = sty.Height
		if sty.geometry().BoxSizing == borderBox {
			h -= vertChrome
		}
	} else if intr := containmentIntrinsicHeight(&sty); intr >= 0 {
		h = intr
	}

	if sty.geometry().MinHeight > 0 {
		minH := sty.geometry().MinHeight
		if sty.geometry().BoxSizing == borderBox {
			minH -= vertChrome
		}
		if h < minH {
			h = minH
		}
	}

	if sty.geometry().MaxHeight >= 0 {
		maxH := sty.geometry().MaxHeight
		if sty.geometry().BoxSizing == borderBox {
			maxH -= vertChrome
		}
		if h > maxH {
			h = maxH
		}
	}

	if h < 0 {
		h = 0
	}

	return h
}

// isSizeContainer reports whether the style establishes a size query container.
func isSizeContainer(st *ResolvedStyle) bool {
	return st.containment().ContainerType == containerInlineSize || st.containment().ContainerType == containerSize
}
