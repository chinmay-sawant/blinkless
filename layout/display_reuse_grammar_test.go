package layout

import (
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
)

// The grammar of TestDisplayReuseRandom: style sheets, documents and edits.

// reuseGrammarRules are the rules a style sheet is picked from. The class of a
// rule is a name elements can carry.
var reuseGrammarRules = []string{
	// Box model and colors.
	`.pad{padding:7px 3px}`, `.mar{margin:9px 0}`, `.mneg{margin:-4px 2px 6px}`, `.mbig{margin:20px 5px 13px 1px}`,
	`.bord{border:1px solid #888}`, `.bcur{border:2px solid}`, `.btop{border-top:3px solid #c33;border-left:1px dashed #33c}`,
	`.rad{border-radius:8px;background:#def}`, `.bg{background:#eef}`, `.alpha{background:rgba(200,30,30,.3)}`,
	`.grad{background:linear-gradient(90deg,#f80,#08f)}`, `.gcur{background:linear-gradient(currentColor,#fff);min-height:9px}`,
	`.rgrad{background:radial-gradient(circle,#fff,#3a3);padding:4px}`, `.shad{box-shadow:0 2px 5px rgba(0,0,0,.4)}`,
	`.scur{box-shadow:0 2px 3px}`, `.ishad{box-shadow:inset 0 0 4px currentColor;padding:2px}`, `.out{outline:2px solid #0aa;outline-offset:1px}`,
	`.outc{outline:1px dotted currentColor}`, `.red{color:#c00}`, `.inh{color:inherit;background:inherit}`,
	`.cur{background:currentColor;height:5px}`, `.hid{visibility:hidden}`, `.none{display:none}`,
	// Sizes.
	`.w50{width:50%}`, `.w120{width:120px}`, `.mw{max-width:60%;min-width:40px}`, `.h40{height:40px}`, `.h50{height:50%}`,
	`.hwrap{height:180px}`, `.minh{min-height:70%}`, `.cent{margin-left:auto;margin-right:auto;width:60%}`,
	`.bbox{box-sizing:border-box;width:100%;padding:5px}`, `.asp{aspect-ratio:4/1;background:#fe9}`, `.vwh{width:30vw;min-height:3vh}`,
	`.calc{width:calc(100% - 33px)}`,
	// Text.
	`.em{font-size:1.25em;padding:.3em}`, `.rem{font-size:.8rem}`, `.bold{font-weight:bold}`, `.mono{font-family:monospace}`,
	`.ital{font-style:italic}`, `.tc{text-align:center}`, `.tr{text-align:right}`, `.just{text-align:justify}`, `.ind{text-indent:15px}`,
	`.nowrap{white-space:nowrap}`, `.prel{white-space:pre-line}`, `.lh{line-height:1.8}`, `.ls{letter-spacing:1px;word-spacing:3px}`,
	`.und{text-decoration:underline}`, `.strike{text-decoration:line-through red}`, `.tsh{text-shadow:1px 1px 1px #aaa}`,
	`.upper{text-transform:uppercase}`, `.supp{vertical-align:super;font-size:70%}`, `.mid{vertical-align:middle}`,
	`.ell{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}`, `.rtl{direction:rtl}`, `.ltr{direction:ltr;width:130px}`,
	`.clamp{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden}`,
	`.brk{word-break:break-all}`, `.vert{writing-mode:vertical-rl;height:60px}`,
	// Displays.
	`.ib{display:inline-block;padding:2px 5px;background:#dfd}`, `.iblk{display:inline-block;width:70px}`, `.blk{display:block}`,
	`.inl{display:inline}`, `.fr{display:flow-root}`, `.cont{display:contents}`, `.flex{display:flex;gap:6px}`,
	`.flexw{display:flex;flex-wrap:wrap}`, `.flexc{display:flex;flex-direction:column}`, `.flexr{display:flex;flex-direction:row-reverse}`,
	`.flexh{display:flex;flex-direction:column;height:150px}`, `.iflex{display:inline-flex}`, `.between{justify-content:space-between}`,
	`.alc{align-items:center}`, `.albase{align-items:baseline}`, `.g1{flex:1}`, `.g2{flex:2 1 80px}`, `.noshrink{flex:none}`, `.ord{order:-1}`,
	`.zi{z-index:2}`, `.alself{align-self:flex-end}`, `.grid{display:grid;grid-template-columns:repeat(3,1fr);gap:5px}`,
	`.grida{display:grid;grid-template-columns:auto 1fr;align-items:center}`, `.span2{grid-column:span 2}`,
	`.gridf{display:grid;grid-template-columns:repeat(auto-fit,minmax(90px,1fr))}`,
	`.subg{display:grid;grid-template-columns:subgrid;grid-column:span 2}`, `.igrid{display:inline-grid;grid-template-columns:30px 40px}`,
	`.cols{columns:2}`,
	// Stacking, clipping and groups.
	`.rel{position:relative;left:3px;top:2px}`, `.relz{position:relative;z-index:1}`, `.abs{position:absolute;right:4px;top:3px;background:#ff8}`,
	`.absz{position:absolute;z-index:-1;left:10px}`, `.absa{position:absolute}`, `.fix{position:fixed;right:0;bottom:0}`,
	`.stick{position:sticky;top:0;background:#fff}`, `.stickb{position:sticky;bottom:2px}`, `.clip{overflow:hidden;height:46px}`,
	`.clipw{overflow:hidden;border-radius:6px}`, `.scr{overflow:auto;height:60px}`, `.scrx{overflow-x:auto}`, `.op{opacity:.6}`,
	`.tf{transform:translate(4px,3px) rotate(2deg)}`, `.sc{transform:scale(1.1)}`, `.blur{filter:blur(1px)}`,
	`.blend{mix-blend-mode:multiply;background:#fda}`, `.iso{isolation:isolate}`, `.cpath{clip-path:inset(2px)}`, `.contain{contain:content}`,
	`.wc{will-change:transform}`, `.fl{float:left;width:60px}`, `.flr{float:right;width:40px;height:30px;background:#ccc}`, `.clr{clear:both}`,
	// Tables.
	`.coll{border-collapse:collapse}`, `.sep{border-collapse:separate;border-spacing:3px}`, `.tfix{table-layout:fixed;width:100%}`,
	`.tw{width:100%}`, `.vat{vertical-align:top}`, `.vab{vertical-align:bottom}`, `.th30{height:30px}`, `.ehide{empty-cells:hide}`,
	// Print and lists.
	`.pbrk{page-break-after:always}`, `.avoid{break-inside:avoid}`, `.lsq{list-style:square inside}`, `.cnt{counter-increment:k}`,
	`.pbrkb{page-break-before:always}`, `.ltrs{direction:ltr}`, `.over{text-decoration:overline}`, `.pre{white-space:pre}`,
	`.serif{font-family:serif;line-height:1.1}`, `.mcol{margin:-7px 0 17px}`, `.cq{container-type:inline-size}`, `.nomar{margin:0;padding:0}`,
	`.place{place-items:center;place-content:center}`, `.minc{width:min-content}`, `.fitc{width:fit-content}`, `.basis{flex-basis:30%;min-width:0}`,
	`.cntb::before{content:counter(k) " "}`, `.qt::after{content:"!";color:red}`,
}

// reuseGrammarSelectors restyle the classes through the cascade: the theme, a
// state, the place among siblings or an ancestor.
var reuseGrammarSelectors = []string{
	`.dark{background:#15171c;color:#e6e8ee}`, `.dark{color:#9cf}`, `.dark %s{background:#223;color:#dde}`, `.dark %s{border-color:#456}`,
	`.dark %s{padding:6px}`, `.dark %s{box-shadow:0 0 3px #fff}`, `.dark %s{background:linear-gradient(#123,#456)}`, `.dark{--tint:#9cf}`,
	`%s{background:var(--tint,#fed)}`, `.dark %s{display:none}`, `.dark %s{opacity:.5}`, `.dark %s{position:relative}`,
	`.dark %s{outline-color:#f0f}`, `.dark %s{text-decoration:underline}`, `.dark %s{color:#8cf}`, `.dark %s{border-color:transparent}`,
	`.dark %s{color:rgba(255,255,255,.5)}`, `%s:hover{background:#ffb}`, `%s:hover{padding:8px}`, `%s:focus{outline:2px solid blue}`,
	`%s:active{color:#090}`, `%s:hover b{color:#06f}`, `%s:nth-child(odd){background:#f2f2f2}`, `%s:nth-child(even){color:#339;margin-top:3px}`,
	`%s:nth-child(3n+1){padding-left:12px}`, `%s:first-child{margin-top:0}`, `%s:last-child{border-bottom:2px solid #a5a}`,
	`%s:nth-last-child(2){background:#ded}`, `%s + %s{margin-top:11px}`, `%s + %s{border-top:1px solid #0b0}`, `%s ~ %s{color:#747}`,
	`%s > *{margin-bottom:5px}`, `%s > :not(:first-child){border-left:2px solid #aaa}`, `%s %s{background:#efe}`, `%s %s{font-size:.9em}`,
	`%s:empty{height:8px;background:#f99}`, `%s:has(b){background:#eaf}`, `%s:only-child{padding:3px}`, `[title=t1]{color:#a0a}`,
	`[title=t2]{margin-left:9px}`, `td{padding:3px 6px}`, `td,th{border:1px solid #bbb}`, `tr:nth-child(even){background:#eee}`,
	`tr:nth-child(even) td{color:#522}`, `td{border-bottom:2px solid #aac}`, `*{box-sizing:border-box}`, `li{margin:4px 0}`,
	`p{margin:12px 0}`, `table{margin:8px 0}`, `a{color:#06c}`, `body{margin:0}`, `body{line-height:1.5;font-family:sans-serif}`,
	`%s{border-color:currentColor}`, `.dark %s{direction:rtl}`, `.dark %s{display:contents}`, `.dark %s{break-after:page}`,
	`@container (min-width:200px){%s{color:#a30;padding:2px}}`, `@media (min-width:500px){%s{margin-left:7px}}`,
	`span{background:#fea}`, `span{border:1px solid #999;padding:0 2px}`, `b{font-weight:normal}`,
}

// reuseDocNode is one element or text of a generated document.
type reuseDocNode struct {
	key     int
	tag     string // "" for text
	text    string
	classes []string
	attrs   [][2]string
	kids    []*reuseDocNode
	noID    bool
}

func (n *reuseDocNode) clone() *reuseDocNode {
	out := *n
	out.classes, out.attrs, out.kids = slices.Clone(n.classes), slices.Clone(n.attrs), make([]*reuseDocNode, len(n.kids))

	for idx, kid := range n.kids {
		out.kids[idx] = kid.clone()
	}

	return &out
}

func (n *reuseDocNode) id() string { return "n" + strconv.Itoa(n.key) }

func (n *reuseDocNode) write(out *strings.Builder) {
	if n.tag == "" {
		out.WriteString(n.text)

		return
	}

	out.WriteString("<" + n.tag)

	if !n.noID {
		out.WriteString(` id="` + n.id() + `"`)
	}

	if len(n.classes) > 0 {
		out.WriteString(` class="` + strings.Join(n.classes, " ") + `"`)
	}

	for _, attr := range n.attrs {
		out.WriteString(` ` + attr[0] + `="` + attr[1] + `"`)
	}

	out.WriteString(">")

	if n.tag == "br" || n.tag == "hr" || n.tag == "input" {
		return
	}

	for _, kid := range n.kids {
		kid.write(out)
	}

	out.WriteString("</" + n.tag + ">")
}

func (n *reuseDocNode) walk(parent *reuseDocNode, visit func(node, parent *reuseDocNode)) {
	visit(n, parent)

	for _, kid := range slices.Clone(n.kids) {
		kid.walk(n, visit)
	}
}

// drop removes the node with the key and everything below it.
func (n *reuseDocNode) drop(key int) {
	n.kids = slices.DeleteFunc(n.kids, func(kid *reuseDocNode) bool { return kid.key == key })
	for _, kid := range n.kids {
		kid.drop(key)
	}
}

// unwrap puts the children of the node with the key in its place.
func (n *reuseDocNode) unwrap(key int) {
	for at, kid := range n.kids {
		if kid.key == key {
			n.kids = slices.Concat(n.kids[:at], kid.kids, n.kids[at+1:])

			return
		}

		kid.unwrap(key)
	}
}

// reusePatch is an element patch a host makes between two full layouts.
type reusePatch struct {
	id, attr, value string // attr "" sets the text
	kind            int
}

// reuseFrame is one state of the page.
type reuseFrame struct {
	root                 *reuseDocNode
	width                int
	hover, focus, active string
	patches              []reusePatch
}

func (f *reuseFrame) source(rules []string) string {
	var out strings.Builder

	out.WriteString("<html><head><style>" + strings.Join(rules, "\n") + "</style></head><body>")
	f.root.write(&out)
	out.WriteString("</body></html>")

	return out.String()
}

// reuseScript is a whole run: a style sheet and the frames it styles.
type reuseScript struct {
	rules  []string
	opts   Options
	frames []*reuseFrame
}

func (s *reuseScript) clone() *reuseScript {
	out := &reuseScript{rules: slices.Clone(s.rules), opts: s.opts}

	for _, frame := range s.frames {
		next := *frame
		next.root, next.patches = frame.root.clone(), slices.Clone(frame.patches)
		out.frames = append(out.frames, &next)
	}

	return out
}

func (s *reuseScript) String() string {
	var out strings.Builder

	fmt.Fprintf(&out, "zoom %v, rounded %v, inside %v, filters %v\n%s\n", s.opts.Zoom, s.opts.HostRoundedBackgrounds,
		s.opts.InsideBorders, s.opts.HostFilters, strings.Join(s.rules, "\n"))

	for at, frame := range s.frames {
		fmt.Fprintf(&out, "frame %d, width %d, hover %q focus %q active %q patches %+v\n  ",
			at, frame.width, frame.hover, frame.focus, frame.active, frame.patches)
		frame.root.write(&out)
		out.WriteString("\n")
	}

	return out.String()
}

// reuseGrammar makes the script of one seed.
type reuseGrammar struct {
	rng     *rand.Rand
	classes []string
	next    int
	script  *reuseScript
}

func newReuseScript(seed int64, steps int) *reuseScript {
	gen := &reuseGrammar{rng: rand.New(rand.NewSource(seed)), script: &reuseScript{}} //nolint:gosec // a seeded sequence, not a secret
	gen.script.opts = Options{
		RetainState: true, HostRoundedBackgrounds: gen.chance(70), InsideBorders: gen.chance(70), HostFilters: gen.chance(30),
	}

	if gen.chance(15) {
		gen.script.opts.Zoom = 1.5
	}

	gen.sheet()

	frame := &reuseFrame{root: gen.element("div", 0), width: 300 + gen.rng.Intn(500)}
	for range 3 + gen.rng.Intn(5) {
		frame.root.kids = append(frame.root.kids, gen.item(2))
	}

	gen.script.frames = append(gen.script.frames, frame)

	for range steps {
		frame = gen.edit(frame)
		gen.script.frames = append(gen.script.frames, frame)
	}

	return gen.script
}

func (g *reuseGrammar) chance(percent int) bool { return g.rng.Intn(100) < percent }

func (g *reuseGrammar) class() string { return g.classes[g.rng.Intn(len(g.classes))] }

func (g *reuseGrammar) sheet() {
	for _, at := range g.rng.Perm(len(reuseGrammarRules))[:6+g.rng.Intn(14)] {
		rule := reuseGrammarRules[at]
		g.classes = append(g.classes, rule[1:strings.IndexAny(rule, "{:")])
		g.script.rules = append(g.script.rules, rule)
	}

	for _, at := range g.rng.Perm(len(reuseGrammarSelectors))[:3+g.rng.Intn(12)] {
		rule := reuseGrammarSelectors[at]
		for strings.Contains(rule, "%s") {
			rule = strings.Replace(rule, "%s", "."+g.class(), 1)
		}

		g.script.rules = append(g.script.rules, rule)
	}
}

func (g *reuseGrammar) element(tag string, classPercent int) *reuseDocNode {
	g.next++
	node := &reuseDocNode{key: g.next, tag: tag, noID: g.chance(25)}

	for g.chance(classPercent) && len(node.classes) < 3 {
		node.classes = append(node.classes, g.class())
	}

	return node
}

func (g *reuseGrammar) words() *reuseDocNode {
	g.next++

	pool := []string{"alpha", "be", "gamma ray", "12:31", "404", "a longer run of words", "x", "incomprehensibilities", "two  spaces", "tail"}
	words := make([]string, 1+g.rng.Intn(3)*g.rng.Intn(4))

	for idx := range words {
		words[idx] = pool[g.rng.Intn(len(pool))]
	}

	return &reuseDocNode{key: g.next, text: strings.Join(words, " ")}
}

func (g *reuseGrammar) inline(parent *reuseDocNode) *reuseDocNode {
	parent.kids = append(parent.kids, g.words())

	for range g.rng.Intn(4) {
		kid := g.element([]string{"b", "span", "a", "code", "em", "br", "sub", "span"}[g.rng.Intn(8)], 45)
		if kid.tag == "a" && g.chance(70) {
			kid.attrs = append(kid.attrs, [2]string{"href", []string{"#one", "https://x.test/"}[g.rng.Intn(2)]})
		}

		kid.kids = append(kid.kids, g.words())
		parent.kids = append(parent.kids, kid)

		if g.chance(60) {
			parent.kids = append(parent.kids, g.words())
		}
	}

	return parent
}

func (g *reuseGrammar) row() *reuseDocNode {
	row := g.element("tr", 20)

	for range 2 + g.rng.Intn(2) {
		cell := g.element([]string{"td", "td", "td", "th"}[g.rng.Intn(4)], 30)
		if g.chance(6) {
			cell.attrs = append(cell.attrs, [2]string{[]string{"colspan", "rowspan"}[g.rng.Intn(2)], "2"})
		}

		switch {
		case g.chance(15):
			cell.kids = append(cell.kids, g.item(0))
		case g.chance(92):
			g.inline(cell)
		}

		row.kids = append(row.kids, cell)
	}

	return row
}

func (g *reuseGrammar) item(depth int) *reuseDocNode {
	kind := g.rng.Intn(20)
	if depth == 0 {
		kind = g.rng.Intn(9)
	}

	switch {
	case kind < 5:
		return g.inline(g.element("div", 60))
	case kind < 7:
		return g.inline(g.element([]string{"p", "h3", "pre", "blockquote"}[g.rng.Intn(4)], 40))
	case kind == 7:
		return g.element([]string{"div", "hr", "input", "section"}[g.rng.Intn(4)], 60)
	case kind == 8:
		list := g.element([]string{"ul", "ol"}[g.rng.Intn(2)], 30)
		for range 1 + g.rng.Intn(4) {
			list.kids = append(list.kids, g.inline(g.element("li", 30)))
		}

		return list
	case kind < 11:
		table, body := g.element("table", 50), g.element("tbody", 10)
		for range 2 + g.rng.Intn(5) {
			body.kids = append(body.kids, g.row())
		}

		table.kids = append(table.kids, body)

		return table
	default:
		box := g.element([]string{"div", "section", "ul", "a", "div", "div"}[g.rng.Intn(6)], 75)
		if box.tag == "a" {
			box.attrs = append(box.attrs, [2]string{"href", "#top"})
		}

		for range 1 + g.rng.Intn(5) {
			if g.chance(12) {
				box.kids = append(box.kids, g.words())
			}

			box.kids = append(box.kids, g.item(depth-1))
		}

		return box
	}
}

// pick returns a random element that accept takes, and its parent.
func (g *reuseGrammar) pick(
	root *reuseDocNode, accept func(node, parent *reuseDocNode) bool,
) (*reuseDocNode, *reuseDocNode) {
	var nodes, parents []*reuseDocNode

	root.walk(nil, func(node, parent *reuseDocNode) {
		if accept(node, parent) {
			nodes, parents = append(nodes, node), append(parents, parent)
		}
	})

	if len(nodes) == 0 {
		return nil, nil
	}

	at := g.rng.Intn(len(nodes))

	return nodes[at], parents[at]
}

func reuseIsElement(node, _ *reuseDocNode) bool { return node.tag != "" }

func reuseIsContainer(node, _ *reuseDocNode) bool {
	return node.tag == "div" || node.tag == "section" || node.tag == "tbody"
}

func reuseInContainer(node, parent *reuseDocNode) bool {
	return parent != nil && node.tag != "" && reuseIsContainer(parent, nil)
}

func reuseHasKids(node, _ *reuseDocNode) bool { return len(node.kids) > 1 }

func toggleReuseClass(node *reuseDocNode, class string) {
	if at := slices.Index(node.classes, class); at >= 0 {
		node.classes = slices.Delete(node.classes, at, at+1)
	} else {
		node.classes = append(node.classes, class)
	}
}

func (g *reuseGrammar) fresh(container *reuseDocNode) *reuseDocNode {
	if container.tag == "tbody" {
		return g.row()
	}

	return g.item(g.rng.Intn(2))
}

func (g *reuseGrammar) insert(container, node *reuseDocNode) {
	container.kids = slices.Insert(container.kids, g.rng.Intn(len(container.kids)+1), node)
}

func (g *reuseGrammar) edit(last *reuseFrame) *reuseFrame {
	frame := *last
	frame.root, frame.patches = last.root.clone(), nil

	if g.chance(20) {
		g.patch(&frame)
	}

	for range 1 + g.rng.Intn(2) {
		g.change(&frame)
	}

	return &frame
}

func (g *reuseGrammar) change(frame *reuseFrame) {
	root := frame.root

	switch kind := g.rng.Intn(28); kind {
	case 0, 1, 2, 3: // stream: one comes, one goes
		list, _ := g.pick(root, func(node, _ *reuseDocNode) bool { return reuseIsContainer(node, nil) && reuseHasKids(node, nil) })
		if list != nil {
			list.kids = append(list.kids[1:], g.fresh(list))
		}
	case 4, 5:
		list, _ := g.pick(root, reuseIsContainer)
		g.insert(list, g.fresh(list))
	case 6, 7:
		node, parent := g.pick(root, func(node, parent *reuseDocNode) bool { return parent != nil && node.tag != "" })
		if node != nil && len(root.kids) > 2 {
			parent.drop(node.key)
		}
	case 8, 9:
		g.move(root)
	case 10, 11: // swap two siblings
		if list, _ := g.pick(root, reuseHasKids); list != nil {
			one, two := g.rng.Intn(len(list.kids)), g.rng.Intn(len(list.kids))
			list.kids[one], list.kids[two] = list.kids[two], list.kids[one]
		}
	case 12, 13, 14:
		if node, _ := g.pick(root, func(node, _ *reuseDocNode) bool { return node.tag == "" }); node != nil {
			node.text = g.words().text
		}
	case 15, 16, 17:
		node, _ := g.pick(root, reuseIsElement)
		toggleReuseClass(node, g.class())
	case 18, 19, 20, 21:
		toggleReuseClass(root, "dark")
	case 22:
		g.attribute(root)
	case 23:
		if g.chance(40) {
			frame.width = 300 + g.rng.Intn(500)
		}
	case 24, 25:
		if node, _ := g.pick(root, func(node, _ *reuseDocNode) bool { return node.tag != "" && !node.noID }); node != nil {
			*[]*string{&frame.hover, &frame.hover, &frame.focus, &frame.active}[g.rng.Intn(4)] = node.id()
		}
	case 26: // a second copy of something
		if node, parent := g.pick(root, reuseInContainer); node != nil {
			twin := node.clone()
			twin.walk(nil, func(node, _ *reuseDocNode) {
				g.next++
				node.key = g.next
			})
			g.insert(parent, twin)
		}
	default: // the same page again
	}
}

func (g *reuseGrammar) move(root *reuseDocNode) {
	node, parent := g.pick(root, reuseInContainer)
	if node == nil {
		return
	}

	parent.drop(node.key)

	list, _ := g.pick(root, func(list, _ *reuseDocNode) bool {
		return reuseIsContainer(list, nil) && (list.tag == "tbody") == (node.tag == "tr")
	})
	if list != nil {
		g.insert(list, node)
	}
}

func (g *reuseGrammar) attribute(root *reuseDocNode) {
	node, _ := g.pick(root, reuseIsElement)
	choices := [][2]string{
		{"title", "t1"}, {"title", "t2"}, {"dir", "rtl"}, {"lang", "de"}, {"style", "padding:9px"}, {"style", "color:#123"},
		{"style", "background:#abc"}, {"href", "#moved"}, {"href", "https://y.test/"}, {"hidden", ""}, {"style", "width:77%"},
		{"style", "margin:0 0 14px"}, {"colspan", "2"},
	}
	choice := choices[g.rng.Intn(len(choices))]

	for idx := range node.attrs {
		if node.attrs[idx][0] == choice[0] {
			if node.attrs[idx] == choice {
				node.attrs = slices.Delete(node.attrs, idx, idx+1)
			} else {
				node.attrs[idx] = choice
			}

			return
		}
	}

	node.attrs = append(node.attrs, choice)
}

// patch edits elements of the display on screen. The next template run either
// has the same change or, as often, still has the old value.
func (g *reuseGrammar) patch(frame *reuseFrame) {
	for range 1 + g.rng.Intn(2) {
		node, _ := g.pick(frame.root, func(node, parent *reuseDocNode) bool {
			return parent != nil && node.tag != "" && !node.noID && len(node.kids) == 1 && node.kids[0].tag == ""
		})
		if node == nil {
			return
		}

		patch := reusePatch{id: node.id(), kind: g.rng.Intn(4)}
		keep := g.chance(50)

		switch g.rng.Intn(4) {
		case 0, 1:
			patch.value = g.words().text
			if text := node.kids[0].text; g.chance(50) && strings.Contains(text, "12:31") {
				patch.value = strings.ReplaceAll(text, "12:31", "13:21")
			}

			if keep {
				node.kids[0].text = patch.value
			}
		case 2:
			changed := node.clone()
			toggleReuseClass(changed, g.class())
			patch.attr, patch.value = "class", strings.Join(changed.classes, " ")

			if keep {
				node.classes = changed.classes
			}
		default:
			patch.attr, patch.value = "style", []string{"color:#714", "background:#cfc", "padding:4px", "width:88px"}[g.rng.Intn(4)]
		}

		frame.patches = append(frame.patches, patch)
	}
}
