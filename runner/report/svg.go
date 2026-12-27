package report

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

type bar struct {
	name          string
	a, b          float64
	before, after string
	scale         float64
}

const svgMarker = "<!-- agent-evals generated chart -->\n"

func canvas(out *strings.Builder, title string, width, height int) {
	out.WriteString(svgMarker)
	fmt.Fprintf(out, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img"><title>%s</title><rect width="100%%" height="100%%" rx="10" fill="#f6f8fa"/><g fill="#1f2937" font-family="system-ui,sans-serif" font-size="14"><text x="24" y="32" font-size="18" font-weight="bold">%s</text>`, width, height, width, height, html.EscapeString(title), html.EscapeString(title))
}
func chart(md *strings.Builder, files map[string]string, b Batch, kind, title string, bars []bar) {
	var svg strings.Builder
	w := 900
	for _, v := range bars {
		w = max(w, 60+16*utf8.RuneCountInString(v.name))
	}
	canvas(&svg, title+" · 蓝色为对照，绿色为本次", w, 56+len(bars)*90)
	for i, v := range bars {
		y := 72 + 90*i
		fmt.Fprintf(&svg, `<text x="24" y="%d">%s</text>`, y, html.EscapeString(v.name))
		for j, n := range []float64{v.a, v.b} {
			y += 21
			length := 0.
			if v.scale > 0 {
				length = n / v.scale * float64(w-240)
			}
			fmt.Fprintf(&svg, `<rect x="24" y="%d" width="%.2f" height="13" rx="3" fill="%s"/><text x="%d" y="%d">%s</text>`, y-12, length, []string{"#365fa4", "#087965"}[j], w-200, y, []string{v.before, v.after}[j])
		}
	}
	name := "charts/" + kind + "-" + b.ID + ".svg"
	files[series(b.Tag)+"/"+name] = svg.String() + "</g></svg>\n"
	fmt.Fprintf(md, "\n![%s，蓝色为对照，绿色为本次，各行独立刻度](%s)\n", title, name)
}
func trend(points []Batch) string {
	var svg, line strings.Builder
	step := 200
	for _, b := range points {
		step = max(step, 16*utf8.RuneCountInString(b.ID)+30, 16*len(b.Tag)+30)
	}
	canvas(&svg, "同条件全量回归 · 通过率", step*len(points), 306)
	for i, b := range points {
		s, _, _ := b.scores()
		x := step*i + step/2
		y := 214 - 140*s.passed/s.planned
		fmt.Fprintf(&line, "%d,%d ", x, y)
		fmt.Fprintf(&svg, `<circle cx="%d" cy="%d" r="5" fill="#087965"/><g text-anchor="middle"><text x="%d" y="%d">%s</text><text x="%d" y="251">%s</text><text x="%d" y="276">%s</text></g>`, x, y, x, y-12, s, x, b.Tag, x, html.EscapeString(b.ID))
	}
	fmt.Fprintf(&svg, `<polyline fill="none" stroke="#087965" stroke-width="3" points="%s"/></g></svg>`, line.String())
	return svg.String() + "\n"
}
