package render

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

func languageSection(series []activity.Language, window activity.Window, view layout) section {
	s := newCanvas(view)
	s.heading("Lines changed", window, 28)
	if len(series) == 0 {
		s.text(s.margin, 60, muted, "No qualifying changes")
		return s.section("No qualifying changes", 80)
	}
	height := 160
	if view == mobile {
		height = 112
	}
	base := height + 46
	totals := make([]int, len(series[0].Weeks))
	total := 0
	for _, l := range series {
		total += l.Total
		for i, n := range l.Weeks {
			totals[i] += n
		}
	}
	peak := slices.Max(totals)
	clear(totals)
	dx := float64(s.right()-s.margin) / float64(len(totals)-1)
	x := func(i int) float64 { return float64(s.margin) + float64(i)*dx }
	y := func(i int) float64 { return float64(base) - float64(height)*float64(totals[i])/float64(peak) }
	bottom := fmt.Sprintf("L%d %dH%d", s.right(), base, s.margin)
	colors := []string{"#78dce8", "#ff79ae", "#bd93f9", "#edcd77", "#80deb1", "#ffad79"}
	lx, ly := s.margin, base+26
	var desc strings.Builder
	desc.WriteString("Lines changed by language: ")
	for k, l := range series {
		color := colors[k%len(colors)]
		if l.Name == "Other" {
			color = "#99a8bc"
		}
		for i, n := range l.Weeks {
			totals[i] += n
		}
		var top, back strings.Builder
		fmt.Fprintf(&top, "M%d %.1f", s.margin, y(0))
		// Use horizontal tangents at each bucket so adjacent bands cannot cross.
		for i := 1; i < len(totals); i++ {
			fmt.Fprintf(&top, "C%.1f %.1f %.1f %.1f %.1f %.1f", x(i-1)+dx/3, y(i-1), x(i)-dx/3, y(i), x(i), y(i))
		}
		fmt.Fprintf(&back, "L%d %.1f", s.right(), y(len(totals)-1))
		for i := len(totals) - 1; i > 0; i-- {
			fmt.Fprintf(&back, "C%.1f %.1f %.1f %.1f %.1f %.1f", x(i)-dx/3, y(i), x(i-1)+dx/3, y(i-1), x(i-1), y(i-1))
		}
		fmt.Fprintf(s, `<defs><pattern id="p%d" width="6" height="6" patternUnits="userSpaceOnUse"><rect width="6" height="6" fill="%s" opacity=".10"/><path d="M0 0h2v2H0z M3 3h2v2H3z" fill="%s" opacity=".58"/></pattern></defs>
<path d="%s%sZ" fill="url(#p%d)"/>
<path d="%s" fill="none" stroke="%s" opacity=".75"/>
`, k, color, color, top.String(), bottom, k, top.String(), color)
		bottom = back.String()
		pct := fmt.Sprintf("%.1f%%", 100*float64(l.Total)/float64(total))
		width := s.length(l.Name + " " + pct)
		if lx+width > s.right() {
			ly += s.size + 9
			lx = s.margin
		}
		s.text(lx, ly, color, l.Name)
		s.text(lx+s.length(l.Name+" "), ly, ink, pct)
		lx += width + 21
		fmt.Fprintf(&desc, "%s %s. ", l.Name, pct)
	}
	return s.section(desc.String(), ly+20)
}
