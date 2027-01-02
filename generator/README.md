# Profile generator

Generate one continuous terminal or standalone sections for a GitHub README. The CLI never edits Markdown, commits, or pushes.

## Run it

Use Go 1.24 or later. CI and unattended refresh use the latest Go 1.27 patch. History collection also needs Git, `df -Pk`, and system timezone data (macOS or Linux). From the profile repository root:

```sh
(cd generator && go test ./... && go build -o /tmp/profile .)
/tmp/profile generate
/tmp/profile generate toolkit
/tmp/profile generate languages -config profile.toml -output /tmp/preview
```

With `[intro]` in `profile.toml`, `generate` combines the configured sections into `assets/profile.svg`, `assets/profile-mobile.svg`, and a text alternative at `assets/profile.txt`. Set `login`, `quote`, `author`, `name`, and `bio` as shown in [the profile configuration](../profile.toml). The profile image links to the full text report, including the chart's weekly values.

Omit `[intro]` to generate separate files, or pass `toolkit`, `activity`, or `languages` before any flags to export just that section. A section export does not update the combined profile. Paths are relative to the working directory. Files are replaced individually; for publication, generate into a fresh directory and publish it only if the command succeeds.

```toml
account = "octocat"
timezone = "America/New_York"

[toolkit]
Languages = ["Go", "Rust"]
"Developer tools" = ["Neovim", "Git"]

[activity]
window = "12mo"

[languages]
window = "90d"
limit = 4
```

`[toolkit]` alone needs no account, network, or credentials. Use any nonempty labels and arrays of nonempty strings. The generator preserves their order in the file. For the other sections, set a personal GitHub login. The timezone defaults to UTC. Both windows accept `90d` or `12mo`; the example shows their defaults. The language limit is 1–6, default 4, plus `Other` when needed.

Embed just the sections you want. Each includes a narrower version:

```html
<picture>
  <source media="(max-width: 650px)" srcset="assets/languages-mobile.svg">
  <img width="100%" src="assets/languages.svg" alt="Weekly lines changed by language over 90 days">
</picture>
```

## Scope and privacy

With no `PROFILE_TOKEN`, the generator only discovers public repositories owned by `account`, including the profile repository. Organization repositories, collaborator repositories, and repositories GitHub marks as forks are excluded in both modes. Git cannot distinguish copied or imported history inside an otherwise eligible repository. Local public runs use anonymous API calls (normally 60 requests per hour per IP). In Actions running in `account/account`, the built-in `GITHUB_TOKEN` is used for public discovery and reads in other repositories. Reads in the profile repository stay anonymous so they cannot succeed if it becomes private after discovery. Do not substitute a PAT for the workflow credential. The program does not read credentials from `gh` or your Git configuration.

For repeated local previews above the anonymous quota, use a fine-grained PAT for the configured login with **Public repositories** selected and pass it as `PROFILE_TOKEN`. Repository access is determined by the token, so never substitute a broader credential for a public-only preview.

**Optional private activity:** use a [fine-grained PAT](https://github.com/settings/personal-access-tokens/new) owned by the configured personal account, restricted to selected personal repositories. Grant read-only Contents and Pull requests access, plus the default Metadata permission. Supply it as `PROFILE_TOKEN` through a secret manager or Actions secret, never in TOML. A supplied token must identify the configured account; authentication failures stop generation. Changes to the set of repositories visible to a valid token change the report.

The `~/bin/stats` prompt is a visual label for both reports, not an executable to install. Activity and language statistics use the same repository selection, with independent time windows. Neither the images nor the text report indicate whether private collection is enabled. Both formats combine all included work. They contain no repository names, paths, identities, or commit messages from collection. Counts, weekday patterns and languages **are public**, including past snapshots in Git history. Comparing snapshots or subtracting public activity can reveal private patterns. Only authorize repositories for which that disclosure is acceptable. Use a separate output directory to review changes locally before enabling publication.

## How counts work

- Windows include today through the current instant. The 90-day window starts 89 local dates before today. The annual window starts one calendar year before tomorrow. Weekdays and streaks use the configured timezone, including daylight-saving transitions.
- Git scans default-branch metadata for repositories pushed within the longest selected window, then requests diffs only for the selected commits. It counts distinct non-merge commit hashes by author date. The first in-window commit for each author email is resolved through GitHub to match the login; unlinked emails are not attributed. Identical hashes shared by included repositories count once across the report. Repository count includes each repository containing qualifying commits. Unmerged branches and original commits lost to squashing aren't captured.
- Additions and deletions use Git `--numstat` with a 90% rename similarity threshold. To bound diff work, Git skips exhaustive rename matching above a limit of 200 candidates. Unmatched renames then count as full file additions and deletions. Binary changes, common lockfiles, and vendored or generated files recognized by filename are excluded from line totals. [go-enry](https://github.com/go-enry/go-enry) uses paths, not file contents, so ambiguous extensions and generated files can be misclassified. Text formats including Markdown and JSON count. Unknown files contribute to `Other`, not the daily language record.
- Common prose, data, configuration, and graphics formats (such as Markdown, plain text, JSON and JSONC, TOML, YAML, and SVG) count toward activity but are excluded from the language chart. TSX counts under TypeScript and JSX under JavaScript in the chart. The chart groups additions **plus** deletions into seven-day buckets starting at the window boundary. The latest bucket can be partial. The legend ranks languages across the entire window. Ties sort by name. Percentages are rounded independently.
- PRs merged and peak PRs opened count authored PRs by merge and creation date respectively. PRs reviewed counts distinct other people's PRs updated during the window with a review submitted by the account during the window, including older PRs. Pages are deduplicated by PR number but do not form a point-in-time snapshot. Only PRs targeting included repositories count. This is not GitHub's contribution calendar.

## Unattended refresh

[The workflow](../.github/workflows/refresh.yml) runs Mondays at 06:17 UTC and manually from **Actions → Refresh profile → Run workflow** on the default branch. It needs Actions and GitHub Pages enabled. Pull requests run the generator checks without collecting or publishing profile data. GitHub may [disable scheduled workflows after 60 days of inactivity](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule).

Public mode requires no custom secrets. For private mode add `PROFILE_TOKEN` under **Settings → Secrets and variables → Actions** and set the Actions variable `PROFILE_REQUIRE_PRIVATE` to `true` so a missing secret fails the run instead of reverting to public mode. Rotate the PAT before expiration. Only trusted changes should reach a branch with access to the secret.

Collection uses one temporary bare clone at a time, checks estimated disk capacity, and allows two minutes per repository. The space check is not a hard disk quota. The workflow allows 15 minutes overall. API limits, inaccessible repositories, malformed responses, and failed Git commands stop the refresh. The workflow checks for both profile SVGs and the text report in a fresh directory before publishing. No collected repositories or intermediate activity data are cached or uploaded.

GitHub Pages uses **Settings → Pages → Source → GitHub Actions**. After the workflow is on the default branch, run **Refresh profile** manually and use the `github-pages` deployment URL to verify that `profile.svg`, `profile-mobile.svg`, and `profile.txt` are publicly readable. The workflow deploys the files to Pages without committing generated assets.
