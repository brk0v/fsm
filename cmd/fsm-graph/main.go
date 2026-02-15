package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	fsmpb "github.com/brk0v/gosm/proto"
	"google.golang.org/protobuf/encoding/prototext"
)

type point struct {
	x float64
	y float64
}

type edge struct {
	from     string
	to       string
	fromPos  point
	toPos    point
	self     bool
	curve    float64
	parallel int
	total    int
}

func main() {
	inPath := flag.String("in", "examples/complex/fsm.textproto", "path to FSM textproto")
	outBase := flag.String("out", "", "output file base path without extension (default: input path without extension)")
	w := flag.Int("width", 1400, "canvas width")
	h := flag.Int("height", 1000, "canvas height")
	flag.Parse()

	machine, err := loadMachine(*inPath)
	if err != nil {
		exitErr("load machine", err)
	}

	states := orderedStates(machine)
	if len(states) == 0 {
		exitErr("validate machine", fmt.Errorf("machine has no states"))
	}

	base := *outBase
	if base == "" {
		ext := filepath.Ext(*inPath)
		base = strings.TrimSuffix(*inPath, ext)
	}

	svgPath := base + ".svg"
	pngPath := base + ".png"
	mermaidPath := base + ".mmd"

	nodeRadius := 52.0
	positions := layoutOnCircle(states, float64(*w), float64(*h), nodeRadius)
	edges := buildEdges(machine, positions)

	if err := writeSVG(svgPath, machine.GetInitialState(), states, positions, edges, *w, *h, nodeRadius); err != nil {
		exitErr("write svg", err)
	}
	if err := writePNG(pngPath, machine.GetInitialState(), states, positions, edges, *w, *h, nodeRadius); err != nil {
		exitErr("write png", err)
	}
	if err := writeMermaid(mermaidPath, machine.GetInitialState(), machine); err != nil {
		exitErr("write mermaid", err)
	}

	fmt.Printf("generated %s, %s and %s\n", svgPath, pngPath, mermaidPath)
}

func exitErr(action string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", action, err)
	os.Exit(1)
}

func loadMachine(path string) (*fsmpb.Machine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m fsmpb.Machine
	if err := prototext.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func orderedStates(m *fsmpb.Machine) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(m.GetStates())+1)

	if s := m.GetInitialState(); s != "" {
		seen[s] = true
		out = append(out, s)
	}

	for _, st := range m.GetStates() {
		if st.GetName() == "" || seen[st.GetName()] {
			continue
		}
		seen[st.GetName()] = true
		out = append(out, st.GetName())
	}

	// Include targets that may not be explicitly declared as a state block.
	for _, st := range m.GetStates() {
		for _, nx := range st.GetNext() {
			if nx == "" || seen[nx] {
				continue
			}
			seen[nx] = true
			out = append(out, nx)
		}
	}

	if len(out) > 1 && out[0] == "" {
		out = out[1:]
	}
	return out
}

func layoutOnCircle(states []string, w, h, nodeRadius float64) map[string]point {
	cx := w / 2
	cy := h / 2
	r := math.Min(w, h)*0.38 - nodeRadius
	if r < nodeRadius*2 {
		r = nodeRadius * 2
	}

	pos := make(map[string]point, len(states))
	for i, s := range states {
		a := -math.Pi/2 + (2*math.Pi*float64(i))/float64(len(states))
		pos[s] = point{x: cx + r*math.Cos(a), y: cy + r*math.Sin(a)}
	}
	return pos
}

func buildEdges(m *fsmpb.Machine, pos map[string]point) []edge {
	type key struct{ from, to string }
	counts := map[key]int{}
	for _, st := range m.GetStates() {
		for _, nx := range st.GetNext() {
			counts[key{from: st.GetName(), to: nx}]++
		}
	}

	totals := map[key]int{}
	for k, v := range counts {
		totals[k] = v
	}

	seen := map[key]int{}
	edges := make([]edge, 0)
	for _, st := range m.GetStates() {
		from := st.GetName()
		for _, nx := range st.GetNext() {
			k := key{from: from, to: nx}
			seen[k]++
			p := seen[k]
			t := totals[k]

			curve := 0.0
			if from != nx {
				rev := totals[key{from: nx, to: from}] > 0
				base := 0.0
				if rev {
					base = 36.0
				}
				if t > 1 {
					mid := float64(t+1) / 2
					curve += (float64(p) - mid) * 22.0
				}
				curve += base
			}

			edges = append(edges, edge{
				from:     from,
				to:       nx,
				fromPos:  pos[from],
				toPos:    pos[nx],
				self:     from == nx,
				curve:    curve,
				parallel: p,
				total:    t,
			})
		}
	}
	return edges
}

func svgEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func writeSVG(path, initial string, states []string, pos map[string]point, edges []edge, w, h int, nodeR float64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	_, _ = fmt.Fprintf(f, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\">\n", w, h, w, h)
	_, _ = fmt.Fprintln(f, "<defs>")
	_, _ = fmt.Fprintln(f, "<marker id=\"arrow\" markerWidth=\"10\" markerHeight=\"7\" refX=\"9\" refY=\"3.5\" orient=\"auto\" markerUnits=\"strokeWidth\">")
	_, _ = fmt.Fprintln(f, "<polygon points=\"0 0, 10 3.5, 0 7\" fill=\"#2b2b2b\" />")
	_, _ = fmt.Fprintln(f, "</marker>")
	_, _ = fmt.Fprintln(f, "</defs>")
	_, _ = fmt.Fprintln(f, "<rect width=\"100%\" height=\"100%\" fill=\"#fafafa\" />")

	for _, e := range edges {
		if e.self {
			loopX := e.fromPos.x + nodeR*0.9
			loopY := e.fromPos.y - nodeR*1.4
			r := nodeR * 0.48
			_, _ = fmt.Fprintf(f, "<path d=\"M %.2f %.2f a %.2f %.2f 0 1 1 -0.1 0\" fill=\"none\" stroke=\"#4a4a4a\" stroke-width=\"2\" marker-end=\"url(#arrow)\" />\n", loopX, loopY, r, r)
			continue
		}

		p0, p1, c := edgePath(e, nodeR)
		_, _ = fmt.Fprintf(f, "<path d=\"M %.2f %.2f Q %.2f %.2f %.2f %.2f\" fill=\"none\" stroke=\"#4a4a4a\" stroke-width=\"2\" marker-end=\"url(#arrow)\" />\n", p0.x, p0.y, c.x, c.y, p1.x, p1.y)
	}

	for _, s := range states {
		p := pos[s]
		fill := "#ffffff"
		stroke := "#166534"
		strokeW := 2
		if s != initial {
			stroke = "#1f2937"
		}
		if s == initial {
			fill = "#ecfdf5"
			strokeW = 3
		}
		_, _ = fmt.Fprintf(f, "<circle cx=\"%.2f\" cy=\"%.2f\" r=\"%.2f\" fill=\"%s\" stroke=\"%s\" stroke-width=\"%d\" />\n", p.x, p.y, nodeR, fill, stroke, strokeW)
		_, _ = fmt.Fprintf(f, "<text x=\"%.2f\" y=\"%.2f\" text-anchor=\"middle\" font-family=\"monospace\" font-size=\"13\" fill=\"#111827\">%s</text>\n", p.x, p.y+4, svgEscape(s))
	}

	if initial != "" {
		_, _ = fmt.Fprintf(f, "<text x=\"20\" y=\"30\" font-family=\"monospace\" font-size=\"14\" fill=\"#14532d\">initial: %s</text>\n", svgEscape(initial))
	}
	_, _ = fmt.Fprintln(f, "</svg>")
	return nil
}

func edgePath(e edge, nodeR float64) (start, end, ctrl point) {
	vx := e.toPos.x - e.fromPos.x
	vy := e.toPos.y - e.fromPos.y
	d := math.Hypot(vx, vy)
	if d == 0 {
		return e.fromPos, e.toPos, e.fromPos
	}
	ux := vx / d
	uy := vy / d

	start = point{x: e.fromPos.x + ux*nodeR, y: e.fromPos.y + uy*nodeR}
	end = point{x: e.toPos.x - ux*nodeR, y: e.toPos.y - uy*nodeR}

	mx := (start.x + end.x) / 2
	my := (start.y + end.y) / 2
	nx := -uy
	ny := ux
	ctrl = point{x: mx + nx*e.curve, y: my + ny*e.curve}
	return start, end, ctrl
}

func writePNG(path, initial string, states []string, pos map[string]point, edges []edge, w, h int, nodeR float64) error {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{250, 250, 250, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, bg)
		}
	}

	edgeColor := color.RGBA{74, 74, 74, 255}
	for _, e := range edges {
		if e.self {
			cx := e.fromPos.x + nodeR*0.9
			cy := e.fromPos.y - nodeR*1.4
			r := nodeR * 0.48
			drawCircleStroke(img, cx, cy, r, edgeColor)
			ax := cx + r
			ay := cy
			drawArrowHead(img, ax, ay, 0, edgeColor)
			continue
		}

		p0, p1, c := edgePath(e, nodeR)
		pts := sampleQuadratic(p0, c, p1, 28)
		for i := 0; i < len(pts)-1; i++ {
			drawLine(img, pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y, edgeColor)
		}
		if len(pts) >= 2 {
			pA := pts[len(pts)-2]
			pB := pts[len(pts)-1]
			ang := math.Atan2(pB.y-pA.y, pB.x-pA.x)
			drawArrowHead(img, pB.x, pB.y, ang, edgeColor)
		}
	}

	nodeBorder := color.RGBA{31, 41, 55, 255}
	initialBorder := color.RGBA{22, 101, 52, 255}
	nodeFill := color.RGBA{255, 255, 255, 255}
	initialFill := color.RGBA{236, 253, 245, 255}
	textColor := color.RGBA{17, 24, 39, 255}

	for _, s := range states {
		p := pos[s]
		fill := nodeFill
		border := nodeBorder
		if s == initial {
			fill = initialFill
			border = initialBorder
		}
		drawFilledCircle(img, p.x, p.y, nodeR, fill)
		drawCircleStroke(img, p.x, p.y, nodeR, border)
		textW := textPixelWidth(s)
		drawText(img, int(p.x)-textW/2, int(p.y)-3, s, textColor)
	}
	if initial != "" {
		drawText(img, 20, 20, "initial: "+initial, color.RGBA{20, 83, 45, 255})
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func sampleQuadratic(p0, c, p1 point, n int) []point {
	if n < 2 {
		n = 2
	}
	pts := make([]point, 0, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		u := 1 - t
		x := u*u*p0.x + 2*u*t*c.x + t*t*p1.x
		y := u*u*p0.y + 2*u*t*c.y + t*t*p1.y
		pts = append(pts, point{x: x, y: y})
	}
	return pts
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 float64, c color.Color) {
	dx := x1 - x0
	dy := y1 - y0
	steps := int(math.Max(math.Abs(dx), math.Abs(dy)))
	if steps == 0 {
		setPixel(img, int(math.Round(x0)), int(math.Round(y0)), c)
		return
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := x0 + dx*t
		y := y0 + dy*t
		setPixel(img, int(math.Round(x)), int(math.Round(y)), c)
	}
}

func drawArrowHead(img *image.RGBA, x, y, angle float64, c color.Color) {
	const size = 9.0
	left := angle + math.Pi - 0.35
	right := angle + math.Pi + 0.35
	drawLine(img, x, y, x+size*math.Cos(left), y+size*math.Sin(left), c)
	drawLine(img, x, y, x+size*math.Cos(right), y+size*math.Sin(right), c)
}

func drawFilledCircle(img *image.RGBA, cx, cy, r float64, c color.Color) {
	r2 := r * r
	x0 := int(cx - r)
	x1 := int(cx + r)
	y0 := int(cy - r)
	y1 := int(cy + r)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if dx*dx+dy*dy <= r2 {
				setPixel(img, x, y, c)
			}
		}
	}
}

func drawCircleStroke(img *image.RGBA, cx, cy, r float64, c color.Color) {
	steps := int(2 * math.Pi * r)
	if steps < 80 {
		steps = 80
	}
	for i := 0; i < steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		x := cx + r*math.Cos(a)
		y := cy + r*math.Sin(a)
		setPixel(img, int(math.Round(x)), int(math.Round(y)), c)
	}
}

func setPixel(img *image.RGBA, x, y int, c color.Color) {
	if !(image.Point{X: x, Y: y}.In(img.Bounds())) {
		return
	}
	img.Set(x, y, c)
}

func writeMermaid(path, initial string, m *fsmpb.Machine) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	_, _ = fmt.Fprintln(f, "stateDiagram-v2")
	if initial != "" {
		_, _ = fmt.Fprintf(f, "    [*] --> %s\n", mermaidStateID(initial))
	}
	for _, st := range m.GetStates() {
		from := st.GetName()
		if from == "" {
			continue
		}
		if len(st.GetNext()) == 0 {
			_, _ = fmt.Fprintf(f, "    %s\n", mermaidStateID(from))
			continue
		}
		for _, nx := range st.GetNext() {
			if nx == "" {
				continue
			}
			_, _ = fmt.Fprintf(f, "    %s --> %s\n", mermaidStateID(from), mermaidStateID(nx))
		}
	}
	return nil
}

func mermaidStateID(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '_' || r == '-':
			b.WriteRune('_')
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "state_unknown"
	}
	id := b.String()
	if id[0] >= '0' && id[0] <= '9' {
		return "s_" + id
	}
	return id
}

func textPixelWidth(s string) int {
	runes := []rune(strings.ToLower(s))
	w := 0
	for i, r := range runes {
		g := glyphFor(r)
		w += len(g[0])
		if i < len(runes)-1 {
			w++
		}
	}
	return w
}

func drawText(img *image.RGBA, x, y int, s string, c color.Color) {
	cursor := x
	runes := []rune(strings.ToLower(s))
	for i, r := range runes {
		g := glyphFor(r)
		drawGlyph(img, cursor, y, g, c)
		cursor += len(g[0])
		if i < len(runes)-1 {
			cursor++
		}
	}
}

func drawGlyph(img *image.RGBA, x, y int, g []string, c color.Color) {
	for yy, row := range g {
		for xx, ch := range row {
			if ch == '#' {
				setPixel(img, x+xx, y+yy, c)
			}
		}
	}
}

func glyphFor(r rune) []string {
	if g, ok := tinyFont[r]; ok {
		return g
	}
	return tinyFont['?']
}

var tinyFont = map[rune][]string{
	'a': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'b': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'c': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'd': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'e': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'f': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'g': {".###.", "#...#", "#....", "#....", "#..##", "#...#", ".###."},
	'h': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'i': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "#####"},
	'j': {"..###", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
	'k': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'l': {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
	'm': {"#...#", "##.##", "#.#.#", "#...#", "#...#", "#...#", "#...#"},
	'n': {"#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#", "#...#"},
	'o': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'p': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'r': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	's': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	't': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'u': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'v': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'w': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "##.##", "#...#"},
	'x': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
	'0': {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"####.", "....#", "....#", ".###.", "....#", "....#", "####."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "#....", "####.", "....#", "....#", "####."},
	'6': {".###.", "#....", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "....#", ".###."},
	'_': {".....", ".....", ".....", ".....", ".....", ".....", "#####"},
	'-': {".....", ".....", ".....", ".###.", ".....", ".....", "....."},
	':': {".....", "..#..", ".....", ".....", "..#..", ".....", "....."},
	' ': {".....", ".....", ".....", ".....", ".....", ".....", "....."},
	'?': {"#####", "....#", "...#.", "..#..", "..#..", ".....", "..#.."},
}
