package render

import (
	"fmt"
	"html"
	"strings"
)

type Intro struct {
	Login, Quote, Author, Name, Bio string
}

func (i Intro) section(view layout) section {
	s := newCanvas(view)
	const promptY = 28
	const command = "~ ❯ fortune"
	account := i.Login + "@github"
	quoteY := 56
	if s.length(account+" "+command) > s.right()-s.margin {
		commandY := s.lines(s.margin, promptY, green, account)
		s.text(s.margin, commandY, purple, command)
		quoteY += commandY - promptY
	} else {
		fmt.Fprintf(s, `<text x="%d" y="%d" fill="%s"><tspan fill="%s">%s</tspan><tspan fill="%s">@</tspan><tspan fill="%s">github</tspan> <tspan fill="%s">~ ❯</tspan> fortune</text>`+"\n", s.margin, promptY, ink, green, html.EscapeString(i.Login), muted, cyan, purple)
	}
	y := s.paragraph(quoteY, muted, "“"+i.Quote+"”")
	s.text(s.margin, y, muted, "— "+i.Author)
	y += s.size + 27
	s.text(s.margin, y, purple, "~ ❯")
	s.text(s.margin+4*s.char, y, ink, "whoami")
	y += s.size + 17
	fmt.Fprintf(s, `<text x="%d" y="%d" font-size="%d" font-weight="bold" fill="#fff">%s</text>`+"\n", s.margin, y, s.size+5, html.EscapeString(i.Name))
	y = s.paragraph(y+s.size+12, ink, i.Bio)
	return s.section(i.Quote+" — "+i.Author+". "+i.Name+". "+i.Bio, y-10)
}

func (s *canvas) paragraph(y int, color, text string) int {
	width := min(76, (s.right()-s.margin)/s.char)
	line := ""
	for _, word := range strings.Fields(text) {
		next := strings.TrimSpace(line + " " + word)
		if line != "" && s.length(next) > width*s.char {
			y = s.lines(s.margin, y, color, line)
			line = word
		} else {
			line = next
		}
	}
	return s.lines(s.margin, y, color, line)
}

func statsPrompt(view layout) section {
	s := newCanvas(view)
	s.prompt("~/bin/stats")
	return s.section("Personal repository statistics.", 33)
}
