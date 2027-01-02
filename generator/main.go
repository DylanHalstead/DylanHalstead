// Command profile generates static GitHub profile images from a TOML file.
package main

import (
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
	"github.com/DylanHalstead/DylanHalstead/generator/internal/render"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "profile:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "generate" {
		return errors.New("usage: profile generate [toolkit|activity|languages] [-config profile.toml] [-output assets]")
	}
	args = args[1:]
	section := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		section = args[0]
		args = args[1:]
	}
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	file := flags.String("config", "profile.toml", "input TOML file")
	output := flags.String("output", "assets", "output directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	cfg, err := load(*file, section)
	if err != nil {
		return err
	}
	var report activity.Report
	if cfg.stats.ActivityWindow != "" || cfg.stats.LanguageWindow != "" {
		options := cfg.stats
		options.PersonalToken = os.Getenv("PROFILE_TOKEN")
		// Use the workflow token only in the excluded profile repository.
		if os.Getenv("GITHUB_ACTIONS") == "true" && strings.EqualFold(os.Getenv("GITHUB_REPOSITORY"), options.Account+"/"+options.Account) {
			options.ActionsToken = os.Getenv("GITHUB_TOKEN")
		}
		report, err = activity.Collect(ctx, options)
		if err != nil {
			return err
		}
	}
	return writeImages(*output, render.Images(cfg.intro, cfg.toolkit, report))
}

func writeImages(dir string, images map[string][]byte) error {
	for name, data := range images {
		if !strings.HasSuffix(name, ".svg") {
			continue
		}
		var root struct {
			XMLName xml.Name `xml:"svg"`
		}
		if xml.Unmarshal(data, &root) != nil {
			return fmt.Errorf("invalid SVG: %s", name)
		}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for name, data := range images {
		if err := save(dir, name, data); err != nil {
			return err
		}
	}
	return nil
}

// save replaces the destination atomically without following a destination symlink.
func save(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(0644)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
