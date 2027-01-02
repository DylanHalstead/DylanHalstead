package render

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

func number(n int) string {
	v := strconv.Itoa(n)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return v
}

type metric struct{ label, value, color string }

func metrics(r activity.Report) []metric {
	return []metric{
		{"Commits", number(r.Commits), ink}, {"PRs merged", number(r.PRsMerged), ink},
		{"PRs reviewed", number(r.PRsReviewed), ink}, {"Repos contributed to", number(r.Repositories), ink},
		{"Lines added", "+" + number(r.LinesAdded), green}, {"Lines removed", "−" + number(r.LinesRemoved), "#ff879e"},
		{"Longest streak", number(r.LongestStreak) + " days", ink}, {"Peak commits/day", number(r.PeakCommits), ink},
		{"Peak PRs opened/day", number(r.PeakPRsOpened), ink}, {"Peak languages/day", number(r.PeakLanguages), ink},
	}
}

func activitySection(r activity.Report, view layout) section {
	s := newCanvas(view)
	s.heading("Activity", r.ActivityWindow, 28)
	var desc strings.Builder
	y := 56
	for i, row := range metrics(r) {
		if i == 6 {
			y += 12
		}
		x, end := s.margin, s.right()
		if view == desktop {
			if i%2 == 0 {
				end = s.width/2 - 18
				fmt.Fprintf(s, `<path d="M%d %dv23" stroke="#3e495c"/>`, s.width/2, y-17)
			} else {
				x = s.width/2 + 18
			}
		}
		s.text(x, y, cyan, row.label)
		right := end - s.length(row.value)
		s.dots(x+s.length(row.label)+10, y-2, right-10)
		s.text(right, y, row.color, row.value)
		fmt.Fprintf(&desc, "%s: %s. ", row.label, row.value)
		if view == mobile || i%2 == 1 {
			y += s.size + 10
		}
	}
	y += 12
	const label = "Commits by weekday"
	s.text(s.margin, y, cyan, label)
	x := s.right() - 352
	if view == mobile {
		x = s.margin
		y += 28
	} else {
		s.dots(s.margin+s.length(label)+10, y-2, x-12)
	}
	if r.Commits == 0 {
		s.text(x, y, muted, "No commits")
		return s.section(desc.String(), y+16)
	}
	s.text(x, y, muted, "Mon")
	s.text(s.right()-3*s.char, y, muted, "Sun")
	peak := slices.Max(r.Weekdays[:])
	step := (s.right() - x - 8*s.char) / 7
	for i, n := range r.Weekdays {
		mid := x + 4*s.char + i*step + step/2
		color := "#90a2bf"
		if n == peak {
			color = purple
		}
		h := int(math.Round(19 * float64(n) / float64(peak)))
		if n > 0 {
			h = max(h, 1)
		}
		fmt.Fprintf(s, `<rect x="%d" y="%d" width="14" height="%d" fill="%s"/>`, mid-7, y+3-h, h, color)
		percent := fmt.Sprintf("%.0f%%", 100*float64(n)/float64(r.Commits))
		fmt.Fprintf(s, "<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" font-size=\"12\" fill=\"%s\">%s</text>\n", mid, y+20, color, percent)
		fmt.Fprintf(&desc, "%s %s. ", []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}[i], percent)
	}
	return s.section(desc.String(), y+34)
}
