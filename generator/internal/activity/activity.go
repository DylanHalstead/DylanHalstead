// Package activity reduces Git and GitHub history to publishable statistics.
package activity

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/go-enry/go-enry/v2"
)

// Report contains no source repository identifiers, author details or event times.
type Report struct {
	ActivityWindow Window
	LanguageWindow Window

	Commits       int
	Repositories  int
	LinesAdded    int
	LinesRemoved  int
	PRsMerged     int
	PRsReviewed   int
	LongestStreak int
	PeakCommits   int
	PeakPRsOpened int
	PeakLanguages int
	Weekdays      [7]int // Monday first
	Languages     []Language
}

// Language holds line additions plus deletions, oldest bucket first.
type Language struct {
	Name  string
	Total int
	Weeks []int
}

// Options selects reporting windows in Now's time zone. A zero window disables its section.
type Options struct {
	Account        string
	PersonalToken  string // opts in to accessible personal private repositories
	ActionsToken   string // only the profile repository's built-in workflow credential
	ActivityWindow Window
	LanguageWindow Window
	Limit          int
	Now            time.Time
}

type day struct {
	commits, opened int
	languages       map[string]bool
}

type collector struct {
	report                Report
	now, start, langStart time.Time
	days                  map[time.Time]*day
	languages             map[string]*Language
	weeks                 int
	authors               map[string]bool
	seen                  map[string]bool
}

// Collect reports activity in personally owned repositories. It returns no report if a source fails.
func Collect(ctx context.Context, opts Options) (Report, error) {
	return collect(ctx, opts, newClient(opts))
}

func collect(ctx context.Context, opts Options, api client) (Report, error) {
	today := dateKey(opts.Now)
	start, err := opts.ActivityWindow.start(today)
	if err != nil {
		return Report{}, err
	}
	langStart, err := opts.LanguageWindow.start(today)
	if err != nil {
		return Report{}, err
	}
	first := start
	if first.IsZero() || (!langStart.IsZero() && langStart.Before(first)) {
		first = langStart
	}
	if first.IsZero() || opts.Now.IsZero() {
		return Report{}, errors.New("missing reporting period")
	}
	c := collector{
		report:    Report{ActivityWindow: opts.ActivityWindow, LanguageWindow: opts.LanguageWindow},
		now:       opts.Now,
		start:     start,
		langStart: langStart,
		days:      make(map[time.Time]*day),
		languages: make(map[string]*Language),
		authors:   make(map[string]bool),
		seen:      make(map[string]bool),
	}
	if !langStart.IsZero() {
		if opts.Limit < 1 || opts.Limit > 6 {
			return Report{}, errors.New("language limit must be 1–6")
		}
		c.weeks = dayIndex(today, langStart)/7 + 1
	}
	repos, err := api.repositories(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("discover repositories: %w", err)
	}
	for _, repo := range repos {
		repoAPI := api.forRepository(repo)
		// Reviews and merges can be recent even if no new commits were pushed.
		if !start.IsZero() {
			if err := repoAPI.pullRequests(ctx, repo, start, c.now, c.recordPull); err != nil {
				return Report{}, err
			}
		}
		if dateKey(repo.PushedAt.In(opts.Now.Location())).Before(first) {
			continue
		}
		err := withClone(ctx, repoAPI.target(repo), func(ctx context.Context, dir string) error {
			return c.scan(ctx, dir, first, func(sha string) (bool, error) { return repoAPI.authored(ctx, repo, sha) })
		})
		if err != nil {
			return Report{}, err
		}
	}
	return c.finish(opts.Limit), nil
}

func (c *collector) recordPull(p pullRequest) {
	if c.inActivity(p.merged) {
		c.report.PRsMerged++
	}
	if c.inActivity(p.opened) {
		c.day(p.opened).opened++
	}
	if c.inActivity(p.reviewed) {
		c.report.PRsReviewed++
	}
}

func (c *collector) scan(ctx context.Context, dir string, first time.Time, authored func(string) (bool, error)) error {
	selected := make(map[string]time.Time)
	contributed := false
	// Git's --since filters by committer date; the report uses author dates.
	err := commits(ctx, dir, func(commit revision) error {
		if !inWindow(commit.at, first, c.now) || commit.email == "" {
			return nil
		}
		mine, known := c.authors[commit.email]
		if !known {
			var err error
			mine, err = authored(commit.sha)
			if err != nil {
				return err
			}
			c.authors[commit.email] = mine
		}
		if !mine {
			return nil
		}
		// Count each repository containing the commit before deduplicating report totals.
		contributed = contributed || c.inActivity(commit.at)
		if c.seen[commit.sha] {
			return nil
		}
		c.seen[commit.sha] = true
		selected[commit.sha] = commit.at
		if c.inActivity(commit.at) {
			c.report.Commits++
			c.day(commit.at).commits++
		}
		return nil
	})
	if err != nil {
		return err
	}
	if contributed {
		c.report.Repositories++
	}
	return changes(ctx, dir, selected, c.change)
}

func (c *collector) day(t time.Time) *day {
	date := dateKey(t.In(c.now.Location()))
	if c.days[date] == nil {
		c.days[date] = &day{languages: make(map[string]bool)}
	}
	return c.days[date]
}

func (c *collector) inActivity(t time.Time) bool {
	return inWindow(t, c.start, c.now)
}

func (f fileChange) language() string {
	switch path.Base(f.path) {
	case "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "go.sum", "bun.lock", "flake.lock":
		return ""
	}
	if strings.HasSuffix(f.path, ".lock") || strings.HasSuffix(f.path, ".generated.go") || enry.IsVendor(f.path) || enry.IsGenerated(f.path, nil) {
		return ""
	}
	if name := enry.GetLanguage(f.path, nil); name != "" {
		return name
	}
	return "Other"
}

func (c *collector) change(t time.Time, change fileChange) {
	name := change.language()
	if name == "" {
		return
	}
	if c.inActivity(t) {
		c.report.LinesAdded += change.added
		c.report.LinesRemoved += change.removed
		if name != "Other" {
			c.day(t).languages[name] = true
		}
	}
	if !inWindow(t, c.langStart, c.now) {
		return
	}
	name = chartLanguage(change.path, name)
	if name == "" {
		return
	}
	lang := c.languages[name]
	if lang == nil {
		lang = &Language{Name: name, Weeks: make([]int, c.weeks)}
		c.languages[name] = lang
	}
	lines := change.added + change.removed
	lang.Total += lines
	lang.Weeks[dayIndex(t.In(c.now.Location()), c.langStart)/7] += lines
}

// Delimit Enry names so membership matches the whole name, not a substring.
const chartLanguageBlacklist = "|AsciiDoc|Markdown|Org|Text|Textile|reStructuredText|" +
	"CSV|INI|JSON|JSON with Comments|JSON5|JSONLD|MiniYAML|TOML|TSV|XML|YAML|" +
	"EditorConfig|Git Attributes|Git Config|Go Module|Go Workspace|" +
	"Mermaid|PlantUML|SVG|"

func chartLanguage(filename, detected string) string {
	// Enry can classify .tsx as XML when no file contents are available.
	if strings.EqualFold(path.Ext(filename), ".tsx") {
		return "TypeScript"
	}
	if strings.Contains(chartLanguageBlacklist, "|"+detected+"|") {
		return ""
	}
	return detected
}

func (c *collector) finish(limit int) Report {
	r := c.report
	streak := 0
	if !c.start.IsZero() {
		today := dateKey(c.now)
		for date := c.start; !date.After(today); date = date.AddDate(0, 0, 1) {
			d := c.days[date]
			if d == nil {
				streak = 0
				continue
			}
			if d.commits > 0 {
				streak++
			} else {
				streak = 0
			}
			r.LongestStreak = max(r.LongestStreak, streak)
			r.PeakCommits = max(r.PeakCommits, d.commits)
			r.PeakPRsOpened = max(r.PeakPRsOpened, d.opened)
			r.PeakLanguages = max(r.PeakLanguages, len(d.languages))
			r.Weekdays[(int(date.Weekday())+6)%7] += d.commits
		}
	}
	r.Languages = c.topLanguages(limit)
	return r
}

func (c *collector) topLanguages(limit int) []Language {
	names := slices.Sorted(maps.Keys(c.languages))
	slices.SortStableFunc(names, func(a, b string) int { return c.languages[b].Total - c.languages[a].Total })
	var top []Language
	other := Language{Name: "Other", Weeks: make([]int, c.weeks)}
	for _, name := range names {
		lang := c.languages[name]
		if name != "Other" && len(top) < limit {
			top = append(top, *lang)
			continue
		}
		other.Total += lang.Total
		for i, v := range lang.Weeks {
			other.Weeks[i] += v
		}
	}
	if other.Total > 0 {
		top = append(top, other)
	}
	return top
}
