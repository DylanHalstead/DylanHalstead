package activity

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	run := func(date, email string, args ...string) {
		t.Helper()
		cmd := git(t.Context(), args...)
		cmd.Dir = dir
		// Keep the committer date outside the window to test filtering by author date.
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_EMAIL="+email, "GIT_AUTHOR_NAME=Alice", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	commit := func(date, email string) { run(date, email, "add", "."); run(date, email, "commit", "-qm", "fixture") }
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("", "", "init", "-q")
	write("old.go", "// old\n")
	commit("2024-12-01T00:00:00Z", "alice@example.org")
	write("app.go", "package app\n// one\n")
	write("image.bin", "a\x00b")
	write("package-lock.json", "{}\n")
	commit("2026-03-08T04:00:00Z", "alice@example.org")
	write("app.go", "package app\n")
	write("a\tb\nfile.py", "print(1)\n")
	commit("2026-03-09T03:00:00Z", "alice@example.org")
	write("x.ts", "let x = 1\n")
	commit("2026-03-09T10:00:00Z", "bob@example.org")
	run("", "", "mv", "app.go", "renamed.go")
	commit("2026-03-09T11:00:00Z", "alice@example.org")
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 3, 7, 0, 0, 0, 0, zone)
	c := collector{now: first.AddDate(0, 0, 3), start: dateKey(first), langStart: dateKey(first), weeks: 1, days: map[time.Time]*day{}, languages: map[string]*Language{}, authors: map[string]bool{"alice@example.org": true, "bob@example.org": false}, seen: map[string]bool{}}
	for range 2 {
		if err := c.scan(t.Context(), dir, dateKey(first), nil); err != nil {
			t.Fatal(err)
		}
	}
	got := c.finish(1)
	if got.Commits != 3 || got.LinesAdded != 3 || got.LinesRemoved != 1 || got.LongestStreak != 3 || got.PeakLanguages != 2 || got.Weekdays != [7]int{1, 0, 0, 0, 0, 1, 1} {
		t.Fatalf("activity: %+v", got)
	}
	want := []Language{{"Go", 3, []int{3}}, {"Other", 1, []int{1}}}
	if !reflect.DeepEqual(got.Languages, want) {
		t.Errorf("languages: %+v", got.Languages)
	}
	if dayIndex(first.AddDate(0, 0, 7), dateKey(first)) != 7 {
		t.Error("weekly bucket shifted across DST")
	}
}

func TestLanguageChartFiltersAndGroupsChanges(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	c := collector{
		now: now, start: dateKey(now), langStart: dateKey(now), weeks: 1,
		days: make(map[time.Time]*day), languages: make(map[string]*Language),
	}
	for _, change := range []fileChange{
		{path: "README.md", added: 20},
		{path: "config.json", removed: 10},
		{path: "app.code-workspace", added: 9},
		{path: "settings.jsonc", removed: 2},
		{path: "settings.json5", added: 3},
		{path: "profile.toml", added: 3},
		{path: "workflow.yaml", removed: 2},
		{path: "notes.txt", added: 3},
		{path: "config.xml", added: 3},
		{path: "go.mod", added: 5},
		{path: ".gitconfig", removed: 1},
		{path: "logo.svg", added: 7},
		{path: "client.ts", added: 2},
		{path: "App.tsx", removed: 3},
		{path: "client.js", added: 4},
		{path: "App.jsx", removed: 2},
		{path: "query.sql", added: 4},
	} {
		c.change(now, change)
	}

	r := c.finish(2)
	if r.LinesAdded != 63 || r.LinesRemoved != 20 {
		t.Errorf("activity totals = +%d/-%d, want +63/-20", r.LinesAdded, r.LinesRemoved)
	}
	want := []Language{
		{Name: "JavaScript", Total: 6, Weeks: []int{6}},
		{Name: "TypeScript", Total: 5, Weeks: []int{5}},
		{Name: "Other", Total: 4, Weeks: []int{4}},
	}
	if !reflect.DeepEqual(r.Languages, want) {
		t.Errorf("language chart = %+v, want %+v", r.Languages, want)
	}
}

func TestPersonalCollection(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := git(t.Context(), "init", "-q", source).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "confidential.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := git(t.Context(), "-C", source, "add", ".").Run(); err != nil {
		t.Fatal(err)
	}
	cmd := git(t.Context(), "-C", source, "commit", "-qm", "private")
	cmd.Env = append(cmd.Env, "GIT_AUTHOR_EMAIL=alice@example.org", "GIT_AUTHOR_NAME=Alice", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org", "GIT_AUTHOR_DATE=2026-12-20T12:00:00Z")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = clone ]; then
 for dest do :; done
 exec %q clone --bare %q "$dest"
fi
exec %q "$@"
`, realGit, source, realGit)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	o := Options{Account: "alice", PersonalToken: "personal", LanguageWindow: "90d", Limit: 4, Now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	a := newClient(o)
	a.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/user":
			return response(200, `{"login":"alice","type":"User"}`), nil
		case "/user/repos":
			return response(200, `[{"name":"confidential","owner":{"login":"alice","type":"User"},"fork":false,"private":true,"pushed_at":"2026-12-20T12:00:00Z"}]`), nil
		case "/repos/alice/confidential/commits":
			return response(200, fmt.Sprintf(`[{"sha":%q,"author":{"login":"alice"}}]`, r.URL.Query().Get("sha"))), nil
		default:
			t.Fatalf("unexpected call %s", r.URL)
			return nil, nil
		}
	})
	got, err := collect(t.Context(), o, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Languages) != 1 || got.Languages[0].Name != "Go" || got.Languages[0].Total != 1 || got.Commits != 0 || strings.Contains(fmt.Sprint(got), "confidential") {
		t.Fatalf("invalid language-only report: %+v", got)
	}
}

func TestPublicCollectionLosesAccess(t *testing.T) {
	opts := Options{Account: "alice", ActivityWindow: Year, Now: time.Now()}
	api := newClient(opts)
	calls := 0
	api.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Authorization") != "" {
			t.Error("unexpected public credential")
		}
		if calls == 1 {
			return response(200, `[{"owner":{"login":"alice","type":"User"},"name":"test","fork":false,"private":false,"pushed_at":"2020-01-01T00:00:00Z"}]`), nil
		}
		return response(404, "private diagnostic"), nil
	})
	if _, err := collect(t.Context(), opts, api); err == nil || calls != 2 || !strings.Contains(err.Error(), "check GitHub access") || strings.Contains(err.Error(), "diagnostic") {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestSkippedLocalMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	// DST advances the clock from Saturday 23:59 to Sunday 01:00.
	first := time.Date(2026, 9, 5, 12, 0, 0, 0, zone)
	c := collector{start: dateKey(first), now: first.AddDate(0, 0, 2), days: make(map[time.Time]*day)}
	for i := range 3 {
		c.day(first.AddDate(0, 0, i)).commits++
	}
	r := c.finish(0)
	if r.LongestStreak != 3 || r.Weekdays != [7]int{1, 0, 0, 0, 0, 1, 1} {
		t.Fatalf("wrong dates: %+v", r)
	}
	sunday := dateKey(first.AddDate(0, 0, 1))
	transition := time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC)
	if inWindow(transition.Add(-time.Second), sunday, c.now) || !inWindow(transition, sunday, c.now) {
		t.Fatal("window starts on wrong local date")
	}
}
