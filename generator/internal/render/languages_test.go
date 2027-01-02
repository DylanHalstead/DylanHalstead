package render

import (
	"encoding/xml"
	"fmt"
	"slices"
	"testing"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

func TestLanguageColor(t *testing.T) {
	for _, tt := range []struct {
		name, want string
	}{
		{"Go", "#00ADD8"},
		{"Rust", "#dea584"},
		{"TypeScript", "#3379c7"},
		{"Lua", "#7070b8"},
		{"Other", muted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := languageColor(tt.name); got != tt.want {
				t.Errorf("color = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLanguageChartKeys(t *testing.T) {
	for _, fixture := range []struct {
		view  layout
		names []string
	}{
		{desktop, []string{"TypeScript", "Go", "Shell", "Lua", "Rust", "Python", "Other"}},
		{mobile, []string{"Go", "TypeScript", "Lua", "Shell", "Python", "Rust", "Other"}},
	} {
		var series []activity.Language
		for i, name := range fixture.names {
			n := len(fixture.names) - i
			series = append(series, activity.Language{Name: name, Total: n, Weeks: []int{0, n, 0}})
		}
		type fill struct {
			Value string `xml:"fill,attr"`
		}
		var svg struct {
			Patterns []struct {
				ID   string `xml:"id,attr"`
				Path struct {
					Color string `xml:"fill,attr"`
				} `xml:"path"`
			} `xml:"defs>pattern"`
			Bands    []fill `xml:"path"`
			Swatches []fill `xml:"rect"`
		}
		if err := xml.Unmarshal(languageSection(series, activity.Quarter, fixture.view).svg(), &svg); err != nil {
			t.Fatal(err)
		}
		if len(svg.Patterns) != len(series) {
			t.Fatalf("got %d patterns for %d languages", len(svg.Patterns), len(series))
		}
		for i, pattern := range svg.Patterns {
			name := series[i].Name
			ref := fmt.Sprintf("url(#%s)", pattern.ID)
			if !slices.Contains(svg.Bands, fill{Value: ref}) {
				t.Errorf("%s: missing pattern %s on band", name, ref)
			}
			want := languageColor(name)
			if pattern.Path.Color != want || !slices.Contains(svg.Swatches, fill{Value: want}) {
				t.Errorf("%s: band and legend should both use %s", name, want)
			}
		}
	}
}
