package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/DylanHalstead/DylanHalstead/generator/internal/activity"
	"github.com/DylanHalstead/DylanHalstead/generator/internal/render"
)

type config struct {
	intro   *render.Intro
	toolkit []render.Category
	stats   activity.Options
}

func load(file, section string) (config, error) {
	var raw struct {
		Account, Timezone string
		Intro             *render.Intro
		Toolkit           map[string][]string
		Activity          struct{ Window activity.Window }
		Languages         struct {
			Window activity.Window
			Limit  int
		}
	}
	raw.Timezone = "UTC"
	raw.Activity.Window = activity.Year
	raw.Languages.Window = activity.Quarter
	raw.Languages.Limit = 4
	meta, err := toml.DecodeFile(file, &raw)
	if err != nil {
		return config{}, err
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return config{}, fmt.Errorf("unknown key: %s", unknown[0])
	}
	selected := func(key string) bool { return (section == "" || section == key) && meta.IsDefined(key) }
	var cfg config
	if section == "" && raw.Intro != nil {
		cfg.intro = raw.Intro
		if cfg.intro.Login == "" || cfg.intro.Name == "" || cfg.intro.Bio == "" || cfg.intro.Quote == "" || cfg.intro.Author == "" {
			return config{}, errors.New("intro requires login, name, bio, quote and author")
		}
	}
	if selected("toolkit") {
		// Iterate TOML keys to preserve declaration order.
		for _, key := range meta.Keys() {
			if len(key) != 2 || key[0] != "toolkit" {
				continue
			}
			items := raw.Toolkit[key[1]]
			if len(items) == 0 || strings.TrimSpace(key[1]) == "" {
				return config{}, errors.New("toolkit requires named categories with at least one item")
			}
			for _, v := range items {
				if strings.TrimSpace(v) == "" {
					return config{}, errors.New("blank toolkit item")
				}
			}
			cfg.toolkit = append(cfg.toolkit, render.Category{Label: key[1], Items: items})
		}
		if len(cfg.toolkit) == 0 {
			return config{}, errors.New("empty toolkit")
		}
	}
	if selected("activity") || selected("languages") {
		zone, err := time.LoadLocation(raw.Timezone)
		if err != nil {
			return config{}, err
		}
		cfg.stats.Account = raw.Account
		cfg.stats.Now = time.Now().In(zone)
		if selected("activity") {
			if raw.Activity.Window == "" {
				return config{}, errors.New("empty activity window")
			}
			cfg.stats.ActivityWindow = raw.Activity.Window
		}
		if selected("languages") {
			if raw.Languages.Window == "" {
				return config{}, errors.New("empty languages window")
			}
			cfg.stats.LanguageWindow = raw.Languages.Window
			cfg.stats.Limit = raw.Languages.Limit
		}
	} else if len(cfg.toolkit) == 0 && cfg.intro == nil {
		return config{}, errors.New("no matching sections configured")
	}
	return cfg, nil
}
