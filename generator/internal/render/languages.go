package render

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
	enry "github.com/go-enry/go-enry/v2"
)

const (
	bandOpacity = 0.10
	markOpacity = 0.80
)

type rgb [3]float64

func parseRGB(hex string) rgb {
	n, _ := strconv.ParseUint(hex[1:], 16, 24)
	return rgb{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
}

func (c rgb) blend(over rgb, alpha float64) rgb {
	return rgb{
		c[0] + (over[0]-c[0])*alpha,
		c[1] + (over[1]-c[1])*alpha,
		c[2] + (over[2]-c[2])*alpha,
	}
}

func (c rgb) luminance() float64 {
	for i, v := range c {
		v /= 255
		if v <= 0.04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func languageColor(name string) string {
	if name == "Other" {
		return muted
	}
	original := enry.GetColor(name)
	base, bg := parseRGB(original), parseRGB(background)
	// The 3:1 target applies to the marks against their tinted band, not the raw hex color.
	for step := 0; step <= 100; step++ {
		c := base.blend(rgb{255, 255, 255}, float64(step)/100)
		for i := range c {
			c[i] = math.Round(c[i])
		}
		band := bg.blend(c, bandOpacity)
		mark := band.blend(c, markOpacity)
		if (mark.luminance()+0.05)/(band.luminance()+0.05) >= 3 {
			if step == 0 {
				return original
			}
			return fmt.Sprintf("#%02x%02x%02x", int(c[0]), int(c[1]), int(c[2]))
		}
	}
	return ink
}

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
	lx, ly := s.margin, base+26
	var desc strings.Builder
	desc.WriteString("Lines changed by language: ")
	for k, l := range series {
		color := languageColor(l.Name)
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
		fmt.Fprintf(s, `<defs><pattern id="p%d" width="6" height="6" patternUnits="userSpaceOnUse"><rect width="6" height="6" fill="%s" opacity="%.2f"/><path d="M0 0h2v2H0z M3 3h2v2H3z" fill="%s" opacity="%.2f"/></pattern></defs>
<path d="%s%sZ" fill="url(#p%d)"/>
<path d="%s" fill="none" stroke="%s"/>
`, k, color, bandOpacity, color, markOpacity, top.String(), bottom, k, top.String(), color)
		bottom = back.String()
		pct := fmt.Sprintf("%.1f%%", 100*float64(l.Total)/float64(total))
		label := l.Name + " " + pct
		const swatchWidth, gap = 16, 6
		width := swatchWidth + gap + s.length(label)
		if lx > s.margin && lx+width > s.right() {
			ly += s.size + 9
			lx = s.margin
		}
		fmt.Fprintf(s, `<rect x="%d" y="%d" width="%d" height="12" rx="2" fill="%s"/>`+"\n", lx, ly-11, swatchWidth, color)
		s.text(lx+swatchWidth+gap, ly, ink, label)
		lx += width + 21
		fmt.Fprintf(&desc, "%s %s. ", l.Name, pct)
	}
	return s.section(desc.String(), ly+20)
}
