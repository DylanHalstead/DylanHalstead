package render

import "github.com/DylanHalstead/DylanHalstead/generator/internal/activity"

type layout int

const (
	desktop layout = iota
	mobile
)

// Images returns desktop and mobile SVGs. An intro combines the sections into
// one profile and adds a text equivalent; otherwise each section stands alone.
func Images(intro *Intro, toolkit []Category, report activity.Report) map[string][]byte {
	images := make(map[string][]byte)
	for _, view := range []layout{desktop, mobile} {
		suffix := ".svg"
		if view == mobile {
			suffix = "-mobile.svg"
		}
		var sections []section
		if len(toolkit) != 0 {
			tools := toolkitSection(toolkit, view)
			if intro != nil {
				sections = append(sections, tools)
			} else {
				images["toolkit"+suffix] = tools.svg()
			}
		}
		addStats := func(name string, part section) {
			if intro == nil {
				images[name+suffix] = statsPrompt(view).svg(part)
				return
			}
			sections = append(sections, part)
		}
		if intro != nil && (report.ActivityWindow != "" || report.LanguageWindow != "") {
			sections = append(sections, statsPrompt(view))
		}
		if report.ActivityWindow != "" {
			addStats("activity", activitySection(report, view))
		}
		if report.LanguageWindow != "" {
			addStats("languages", languageSection(report.Languages, report.LanguageWindow, view))
		}
		if intro != nil {
			images["profile"+suffix] = intro.section(view).svg(sections...)
		}
	}
	if intro != nil {
		images["profile.txt"] = textProfile(*intro, toolkit, report)
	}
	return images
}
