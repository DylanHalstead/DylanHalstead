package render

import "strings"

type Category struct {
	Label string
	Items []string
}

func toolkitSection(rows []Category, view layout) section {
	s := newCanvas(view)
	s.prompt("cat toolkit.txt")
	col := 0
	for _, row := range rows {
		col = max(col, s.length(row.Label))
	}
	x := s.margin + col + 4*s.char
	if view == mobile {
		x -= 2 * s.char
	}
	stacked := x > s.width/2
	if stacked {
		x = s.margin
	}
	y := 58
	var desc strings.Builder
	for _, row := range rows {
		desc.WriteString(row.Label + ": " + strings.Join(row.Items, ", ") + ". ")
		if stacked {
			y = s.lines(s.margin, y, cyan, row.Label)
		} else {
			s.text(s.margin, y, cyan, row.Label)
			s.dots(s.margin+s.length(row.Label)+8, y-2, x-10)
		}
		line := ""
		for _, item := range row.Items {
			if line != "" && s.length(line+" · "+item) > s.right()-x {
				y = s.lines(x, y, ink, line)
				line = ""
			}
			if line != "" {
				line += " · "
			}
			line += item
		}
		y = s.lines(x, y, ink, line) + 5
	}
	return s.section(desc.String(), y-13)
}

func (s *canvas) lines(x, y int, color, v string) int {
	width := (s.right() - x) / s.char
	runes := []rune(v)
	for len(runes) > width {
		s.text(x, y, color, string(runes[:width]))
		runes = runes[width:]
		y += s.size + 7
	}
	s.text(x, y, color, string(runes))
	return y + s.size + 7
}
