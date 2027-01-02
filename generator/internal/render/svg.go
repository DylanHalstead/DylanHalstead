// Package render draws standalone, deterministic terminal-style SVGs.
package render

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

const (
	background = "#090d13"
	ink        = "#dae1eb"
	muted      = "#a4afc3"
	cyan       = "#8be9fd"
	green      = "#64e990"
	purple     = "#bd93f9"
)

type canvas struct {
	strings.Builder
	width, margin, size, char int
}

func newCanvas(view layout) *canvas {
	if view == mobile {
		return &canvas{width: 360, margin: 14, size: 13, char: 8}
	}
	return &canvas{width: 860, margin: 24, size: 15, char: 9}
}

type section struct {
	body, title string
	height      int
	width, size int
}

func (s *canvas) section(title string, height int) section {
	return section{body: s.String(), title: strings.TrimSpace(title), height: height, width: s.width, size: s.size}
}

// svg stacks sections rendered at the same layout width.
func (s section) svg(rest ...section) []byte {
	var body strings.Builder
	body.WriteString(s.body)
	height, title := s.height, s.title
	for _, part := range rest {
		fmt.Fprintf(&body, "<g transform=\"translate(0 %d)\">\n%s</g>\n", height, part.body)
		height += part.height
		title += " " + part.title
	}
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s" font-family="Menlo,Consolas,'Liberation Mono',monospace" font-size="%d">
<title>%s</title>
<rect width="100%%" height="100%%" rx="6" fill="%s"/>
%s</svg>
`, s.width, height, s.width, height, html.EscapeString(title), s.size, html.EscapeString(title), background, body.String())
}

func (s *canvas) text(x, y int, color, value string) {
	fmt.Fprintf(s, "<text x=\"%d\" y=\"%d\" fill=\"%s\">%s</text>\n", x, y, color, html.EscapeString(value))
}

func (s *canvas) length(v string) int { return s.char * utf8.RuneCountInString(v) }
func (s *canvas) right() int          { return s.width - s.margin }

func (s *canvas) dots(x, y, end int) {
	if end > x {
		fmt.Fprintf(s, `<path d="M%d %dH%d" fill="none" stroke="#52627e" stroke-width="1.5" stroke-dasharray="1.5 3"/>`+"\n", x, y, end)
	}
}

func (s *canvas) prompt(cmd string) {
	s.text(s.margin, 28, purple, "~ ❯")
	s.text(s.margin+4*s.char, 28, "#f1f4f7", cmd)
}

func (s *canvas) heading(title string, window activity.Window, y int) {
	label := window.Label()
	s.text(s.margin, y, green, title)
	x := s.right() - s.length(label)
	s.dots(s.margin+s.length(title)+10, y-5, x-10)
	s.text(x, y, muted, label)
}
