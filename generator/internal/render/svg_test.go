package render

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
)

func TestStandaloneSVGs(t *testing.T) {
	for _, view := range []layout{desktop, mobile} {
		for name, part := range map[string]section{
			"empty activity":  activitySection(activity.Report{ActivityWindow: activity.Year}, view),
			"empty languages": languageSection(nil, activity.Quarter, view),
			"sparse changes":  languageSection([]activity.Language{{Name: "C & C++", Weeks: []int{0, 1, 0}, Total: 1}}, activity.Quarter, view),
			"long labels":     toolkitSection([]Category{{Label: strings.Repeat("w", 120), Items: []string{strings.Repeat("a", 150)}}}, view),
		} {
			image := part.svg()
			var root struct {
				XMLName xml.Name `xml:"svg"`
				Title   string   `xml:"title"`
			}
			if err := xml.Unmarshal(image, &root); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if root.Title == "" {
				t.Errorf("%s: missing title", name)
			}
			for _, s := range []string{"NaN", "+Inf", "-Inf", "<script", "href="} {
				if bytes.Contains(image, []byte(s)) {
					t.Errorf("%s: unsafe or invalid %q", name, s)
				}
			}
		}
	}
}

func TestLongIntroPromptWrapsOnMobile(t *testing.T) {
	intro := Intro{Login: "alexandria-catherine-montgomery", Quote: "Quote", Author: "Writer", Name: "Alex", Bio: "Biography"}
	var image struct {
		Text []struct {
			Y     int    `xml:"y,attr"`
			Value string `xml:",chardata"`
		} `xml:"text"`
	}
	if err := xml.Unmarshal(intro.section(mobile).svg(), &image); err != nil {
		t.Fatal(err)
	}
	baselines := make(map[string]int)
	for _, line := range image.Text {
		baselines[line.Value] = line.Y
	}
	accountY, commandY, quoteY := baselines[intro.Login+"@github"], baselines["~ ❯ fortune"], baselines["“Quote”"]
	if !(0 < accountY && accountY < commandY && commandY < quoteY) {
		t.Errorf("expected separate lines for the account, command, and quote; got baselines %d, %d, %d", accountY, commandY, quoteY)
	}
}

func TestReportFormatsAgree(t *testing.T) {
	report := activity.Report{
		ActivityWindow: activity.Year, LanguageWindow: activity.Quarter,
		Commits: 4, Weekdays: [7]int{3, 0, 0, 0, 0, 0, 1},
		Languages: []activity.Language{{Name: "Go", Total: 6, Weeks: []int{2, 4, 0}}, {Name: "Other", Total: 2, Weeks: []int{0, 2, 0}}},
	}
	intro := Intro{Login: "alex", Name: "Alex", Quote: "Quote", Author: "Writer", Bio: "Biography"}
	combined := Images(&intro, []Category{{Label: "Tools", Items: []string{"Go", "Git"}}}, report)
	standalone := Images(nil, nil, report)
	for _, value := range []string{"Tools: Go, Git", "Monday: 75%", "Sunday: 25%", "Go (75.0%): 2 4 0", "Other (25.0%): 0 2 0"} {
		if !bytes.Contains(combined["profile.txt"], []byte(value)) {
			t.Errorf("text report missing %q", value)
		}
	}
	for _, suffix := range []string{".svg", "-mobile.svg"} {
		for name, expected := range map[string][]string{"profile": {"Go 75.0%", "Other 25.0%", "Sun 25%"}, "languages": {"Go 75.0%", "Other 25.0%"}, "activity": {"Sun 25%"}} {
			data := standalone[name+suffix]
			if name == "profile" {
				data = combined[name+suffix]
			}
			if bytes.Count(data, []byte("~/bin/stats")) != 1 {
				t.Errorf("%s%s: expected a single stats prompt", name, suffix)
			}
			for _, value := range expected {
				if !bytes.Contains(data, []byte(value)) {
					t.Errorf("%s%s missing %q", name, suffix, value)
				}
			}
		}
	}
}

func TestBookends(t *testing.T) {
	r := activity.Report{Commits: 100, Weekdays: [7]int{15, 24, 18, 21, 13, 6, 3}}
	for _, view := range []layout{desktop, mobile} {
		img := string(activitySection(r, view).svg())
		if !strings.Contains(img, ">Mon</text>") || !strings.Contains(img, ">Sun</text>") || strings.Contains(img, ">Tue</text>") {
			t.Fatal("expected only Monday/Sunday bookends")
		}
		if !strings.Contains(img, `fill="#bd93f9">24%</text>`) || strings.Count(img, "%</text>") != 7 {
			t.Error("missing weekday percentages or peak highlight")
		}
	}
}
