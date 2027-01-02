package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

// GitHub doesn't expose an embedded SVG's internal title as alternative text.
func textProfile(intro Intro, toolkit []Category, report activity.Report) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "“%s” — %s\n\n%s\n\n%s\n", intro.Quote, intro.Author, intro.Name, intro.Bio)
	if len(toolkit) > 0 {
		b.WriteString("\nToolkit\n")
		for _, row := range toolkit {
			fmt.Fprintf(&b, "%s: %s\n", row.Label, strings.Join(row.Items, ", "))
		}
	}
	if report.ActivityWindow != "" {
		fmt.Fprintf(&b, "\nPersonal repository activity — %s\n", report.ActivityWindow.Label())
		for _, row := range metrics(report) {
			fmt.Fprintf(&b, "%s: %s\n", row.label, row.value)
		}
		if report.Commits > 0 {
			b.WriteString("\nCommits by weekday\n")
			for i, n := range report.Weekdays {
				fmt.Fprintf(&b, "%s: %.0f%%\n", time.Weekday((i+1)%7), 100*float64(n)/float64(report.Commits))
			}
		}
	}
	if report.LanguageWindow != "" {
		fmt.Fprintf(&b, "\nLines added and deleted — %s\n", report.LanguageWindow.Label())
		total := 0
		for _, lang := range report.Languages {
			total += lang.Total
		}
		if total == 0 {
			b.WriteString("No qualifying changes\n")
		} else {
			b.WriteString("Weekly counts, oldest first (last week may be partial)\n")
			for _, lang := range report.Languages {
				fmt.Fprintf(&b, "%s (%.1f%%):", lang.Name, 100*float64(lang.Total)/float64(total))
				for _, n := range lang.Weeks {
					fmt.Fprintf(&b, " %d", n)
				}
				b.WriteByte('\n')
			}
		}
	}
	return []byte(b.String())
}
