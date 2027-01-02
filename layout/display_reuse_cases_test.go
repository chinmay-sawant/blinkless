package layout

import (
	"testing"
)

// reuseCase is a page TestDisplayReuseRandom once failed on, cut down.
type reuseCase struct {
	name, css string
	width     int
	opts      Options
	frames    []string
	patches   []reusePatch // applied to the first frame
}

var reuseCases = []reuseCase{
	{
		name: "flex item in a cell measured after another one",
		css:  ".lh{line-height:1.8} .flex{display:flex;gap:6px} .sc{transform:scale(1.1)}",
		frames: []string{`<table><td><div class="flex lh">gamma</div></td><td><div class="sc"><div class="flex">gamma</div></div></td></table>`,
			`<table><td><div class="flex lh">gamma</div></td><td><div class="sc"><div class="flex">gamma</div></div></td></table>`},
	},
	{
		name: "text measured with a style that is gone", css: ".iflex{display:inline-flex}", width: 778,
		frames: []string{`<table id="t"><td><code id="c" class="iflex">two  spaces</code></td></table>`,
			`<table><th><sub class="iflex">t</sub></th></table><table id="t"><td><code id="c" class="iflex">two  spaces</code></td></table>`},
	},
	{
		name: "owner of an empty row",
		frames: []string{`<h3 style="border:1px solid red"></h3><table><td></td></table>`,
			`<h3 style="border:1px solid red"></h3><table><td></td></table>`},
	},
	{
		name: "sticky box after a copy",
		css:  ".shad{box-shadow:0 2px 5px rgba(0,0,0,.4)} .cpath{clip-path:inset(2px)} .stick{position:sticky;top:0;background:#fff}",
		frames: []string{`<div class="shad">a</div><div class="cpath stick"></div>`,
			`<div class="shad">a</div><div class="cpath stick"></div>`},
	},
	{
		name:   "block inside an inline element",
		frames: []string{`<section><a><div>4</div></a></section>`, `x<section><a><div>4</div></a></section>`},
	},
	{
		name: "columns cut by position", width: 304,
		css: ".bcur{border:2px solid} .cols{columns:2} .grida{display:grid;grid-template-columns:auto 1fr} .abs{position:absolute;right:4px;top:3px}",
		frames: []string{`<a class="abs cols">a<b>b</b><br class="bcur grida"></a>`,
			`<a class="abs cols">a<b>b</b><br class="bcur grida"></a>`},
	},
	{
		name: "gradient row at a rounded height", width: 724,
		css: ".rem{font-size:.8rem} .gcur{background:linear-gradient(currentColor,#fff);min-height:9px}",
		frames: []string{`<a>a<div class="rem">t<div>i</div>b<hr></div></a><table><tr class="gcur"><th>i</th></tr></table>`,
			`<a>a<div class="rem">t<div>i</div><ul>1<li><br>g</li></ul>b<hr></div></a><table><tr class="gcur"><th>i</th></tr></table>`},
	},
	{
		name: "class patch the template takes back", css: ".rad{border-radius:8px;background:#def} .ib{display:inline-block;padding:2px 5px;background:#dfd}",
		frames:  []string{`<b id="b" class="ib"></b>`, `<b id="b" class="ib"></b>`},
		patches: []reusePatch{{id: "b", attr: "class", value: "ib rad"}},
	},
	{
		name:    "text patch of the same width the template takes back",
		frames:  []string{`<p id="p">12:31</p><p>x</p>`, `<p id="p">12:31</p><p>x</p>`},
		patches: []reusePatch{{id: "p", value: "13:21"}},
	},
	{
		name: "underline of an item built left of the page", width: 384,
		css: ".flr{float:right;width:40px;height:30px;background:#ccc} .flexr{display:flex;flex-direction:row-reverse}",
		frames: []string{`<a class="flr flexr" href="#top">incomprehensibilities<b>1</b></a>`,
			`<a class="flr flexr" href="#top"><b>1</b></a>`},
	},
	{
		name: "shadow of a fixed box after a border",
		css:  ".bcur{border:2px solid} .fix{position:fixed;right:0;bottom:0} .dark .fix{box-shadow:0 0 3px #fff}",
		frames: []string{`<div class=""><div class="fix"></div><section class="bcur"></section></div>`,
			`<div class="dark"><div class="fix">t</div><section class="bcur"></section></div>`},
	},
	{
		name: "empty box in nested scroll boxes", css: ".scr{overflow:auto;height:60px} .contain{contain:content} .bg{background:#eef}", width: 363,
		frames: []string{`<div class="scr"><div class="contain"><div class="bg"></div></div></div>`,
			`<div class="scr"><div class="contain"><div class="bg"></div></div></div>`},
	},
	{
		name: "grid item stretched by a new neighbor", css: ".bg{background:#eef} .grid{display:grid;grid-template-columns:repeat(3,1fr);gap:5px}",
		frames: []string{`<div class="grid"><div class="bg"></div></div>`, `<div class="grid">a<div class="bg"></div></div>`},
	},
	{
		name: "shadow moved off its grid", css: ".shad{box-shadow:0 2px 5px rgba(0,0,0,.4)}",
		frames: []string{`<p style="height:10px"></p><div class="shad">a</div>`, `<p style="height:10.7px"></p><div class="shad">a</div>`},
	},
}

func TestDisplayReuseCases(t *testing.T) {
	t.Parallel()

	for _, test := range reuseCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			script := &reuseScript{rules: []string{test.css}, opts: test.opts}
			script.opts.RetainState, script.opts.InsideBorders = true, true

			for at, body := range test.frames {
				frame := &reuseFrame{width: max(test.width, 300), root: &reuseDocNode{text: "<div>" + body + "</div>"}}
				if at > 0 {
					frame.patches = test.patches
				}

				script.frames = append(script.frames, frame)
			}

			if at, problem := script.play(&reuseRunStats{}); problem != "" {
				t.Errorf("frame %d: %s", at, problem)
			}
		})
	}
}
