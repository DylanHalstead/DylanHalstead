package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
	"github.com/DylanHalstead/DylanHalstead/generator/internal/render"
)

func TestContinuousProfile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "profile.toml")
	if err := os.WriteFile(file, []byte(`[intro]
login = "user"
quote = "Test quote"
author = "Author"
name = "Alex"
bio = "I like C++ & Go."
[toolkit]
Languages = ["Go"]
[activity]
[languages]
`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(file, "")
	if err != nil {
		t.Fatal(err)
	}
	images := render.Images(cfg.intro, cfg.toolkit, activity.Report{ActivityWindow: cfg.stats.ActivityWindow, LanguageWindow: cfg.stats.LanguageWindow})
	for _, value := range []string{"I like C++ & Go.", "Languages: Go", "Last 12 months", "Last 90 days", "Commits: 0"} {
		if !bytes.Contains(images["profile.txt"], []byte(value)) {
			t.Errorf("text alternative missing %q", value)
		}
	}
	for _, name := range []string{"profile.svg", "profile-mobile.svg"} {
		data := images[name]
		if bytes.Count(data, []byte("<svg ")) != 1 || bytes.Count(data, []byte(`fill="#090d13"`)) != 1 {
			t.Errorf("%s: expected a single terminal", name)
		}
		if !bytes.Contains(data, []byte(" fortune</text>")) {
			t.Errorf("%s: missing fortune", name)
		}
		for _, label := range []string{"whoami", "cat toolkit.txt", "~/bin/stats", "Last 12 months", "Last 90 days"} {
			if bytes.Count(data, []byte(">"+label+"</text>")) != 1 {
				t.Errorf("%s: expected one visible %q", name, label)
			}
		}
	}
}

func TestStandaloneToolkit(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profile.toml")
	if err := os.WriteFile(cfg, []byte(`[toolkit]
"Z & Z" = ["A < B", "C++"]
"A category" = ["Other"]
[activity]
`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROFILE_TOKEN", "invalid")
	args := []string{"generate", "toolkit", "-config", cfg, "-output", dir}
	var before []byte
	for range 2 {
		if err := run(t.Context(), args); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "toolkit.svg"))
		if err != nil {
			t.Fatal(err)
		}
		if before != nil && !bytes.Equal(before, data) {
			t.Fatal("different output for identical configuration")
		}
		before = data
		first, second := bytes.Index(data, []byte(">Z &amp; Z</text>")), bytes.Index(data, []byte(">A category</text>"))
		if first < 0 || second < first || !bytes.Contains(data, []byte("A &lt; B · C++")) {
			t.Fatalf("lost order or escaping: %s", data)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "toolkit-mobile.svg")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "activity.svg")); !os.IsNotExist(err) {
		t.Fatal("touched unrelated section")
	}
}

func TestFailedGenerationPreservesPublishedFiles(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profile.toml")
	existing := filepath.Join(dir, "toolkit.svg")
	if err := os.WriteFile(existing, []byte("published"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"[activity]\nwindow='bad'", "[languages]\nlimit=0", "[unknown]\nkey=1", "[activity]"} {
		if err := os.WriteFile(cfg, []byte("[toolkit]\nNew=['new']\n"+bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run(t.Context(), []string{"generate", "-config", cfg, "-output", dir}); err == nil {
			t.Errorf("accepted %q", bad)
		}
		data, err := os.ReadFile(existing)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "published" {
			t.Fatal("overwrote previous toolkit on failed collection")
		}
	}
}
