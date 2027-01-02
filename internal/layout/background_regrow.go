package layout

import (
	"context"
	"maps"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A paginating backend can make a box taller than layout did, by pushing its
// content to a later page. Position, size and repeat of a background image all
// depend on the box height, so the layers have to be laid out again.

// BackgroundRepaint returns the background-image operations of one box for a
// new border box, without the group, stacking and opacity state of the box.
type BackgroundRepaint func(posX, posY, width, height float64) []Op

// backgroundRepainter captures what appendBackgroundImage reads. The copy
// outlives the engine, whose styles are pooled and reused after layout.
//
// Every box of one cascade style shares the repainter, since the geometry is an
// argument. A list of a thousand cards then holds one copied style.
func (e *engine) backgroundRepainter(sty *ResolvedStyle, node *html.Node) BackgroundRepaint {
	if node == nil || e.styles[node] != sty {
		return e.newBackgroundRepainter(sty)
	}

	if kept, ok := e.repainters[sty]; ok && kept.images == len(e.imgCache) {
		return kept.paint
	}

	if e.repainters == nil {
		e.repainters = map[*ResolvedStyle]sharedRepainter{}
	}

	paint := e.newBackgroundRepainter(sty)
	e.repainters[sty] = sharedRepainter{paint: paint, images: len(e.imgCache)}

	return paint
}

// sharedRepainter is the repainter of one cascade style. images is how many
// images the layout had loaded: the repainter holds only those.
type sharedRepainter struct {
	paint  BackgroundRepaint
	images int
}

func (e *engine) newBackgroundRepainter(sty *ResolvedStyle) BackgroundRepaint {
	own := detachBackgroundStyle(sty)
	opts, scale, images := e.opts, e.scale, maps.Clone(e.imgCache)

	return func(posX, posY, width, height float64) []Op {
		painter := &engine{opts: opts, ctx: context.Background(), scale: scale, imgCache: images}

		return painter.appendBackgroundImage(nil, own, posX, posY, width, height)
	}
}

func detachBackgroundStyle(sty *ResolvedStyle) *ResolvedStyle {
	own := *sty
	own.groups = nil

	background, borders, containment := *sty.background(), *sty.borders(), *sty.containment()
	content, effects, images := *sty.content(), *sty.effects(), *sty.images()
	positioning, svg := *sty.positioning(), *sty.svg()

	own.backgroundGroup, own.bordersGroup, own.containmentGroup = &background, &borders, &containment
	own.contentGroup, own.effectsGroup, own.imagesGroup = &content, &effects, &images
	own.positioningGroup, own.svgGroup = &positioning, &svg

	return &own
}
