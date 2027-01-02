# Profile generator

Builds the desktop SVG, mobile SVG, and text report for the GitHub profile from [`profile.toml`](../profile.toml).

## Preview locally

Use Go 1.24 or later. Activity collection also needs Git, `df`, and timezone data on Linux or macOS. From the repository root:

```sh
(cd generator && go test ./... && go build -o /tmp/profile .)
preview=$(mktemp -d)
/tmp/profile generate -output "$preview"
```

Open `profile.svg`, `profile-mobile.svg`, or `profile.txt` in the preview directory. The CLI reads `profile.toml` and writes to `assets/` by default. It replaces files individually, so use a fresh directory when preparing a set for publication.

With `[intro]`, the generator combines the configured sections into one profile. Omit it for standalone SVGs, or pass `toolkit`, `activity`, or `languages` after `generate` and before the flags. Toolkit-only generation needs no GitHub account or network access. The two stats windows accept `90d` or `12mo`; `timezone` controls their calendar boundaries and defaults to UTC. The language chart shows four named languages by default (`limit` accepts 1–6), plus `Other` when needed.

## What the stats include

The report uses repositories owned by the configured personal account, including this profile repo. Forks, organization repos, and repos you only collaborate on are excluded. Commit counts use non-merge commits on default branches attributed to the account by GitHub, so they can differ from GitHub’s contribution calendar.

The language chart ranks additions plus deletions in seven-day buckets. Common prose, config, and graphics formats still count toward activity totals but are left out of the chart. Language detection is based on file paths, so ambiguous extensions can be misclassified.

## Publish to GitHub Pages

Set **Settings → Pages → Source** to **GitHub Actions**. The [refresh workflow](../.github/workflows/refresh.yml) runs Mondays at 06:17 UTC. To publish now, use **Actions → Refresh profile → Run workflow** on the default branch. The deployment publishes all three files without committing them.

### Private activity (optional)

The default report uses public repos and needs no custom secret. For private activity, create a fine-grained token for the configured account, limited to selected personal repos with read-only Contents and Pull requests access. Store it as the Actions secret `PROFILE_TOKEN` and set `PROFILE_REQUIRE_PRIVATE=true` as an Actions variable so a missing secret stops the refresh. For a local preview, pass the token through the environment, never through TOML.

Published totals, languages, and weekday patterns combine public and private activity. Even without repo names or paths, these stats can reveal private work. Preview before publishing and only grant access to repos whose activity you’re willing to expose.
