package activity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type client struct {
	account, token string
	private        bool
	http           *http.Client
}

type user struct{ Login, Type string }

type repository struct {
	Name     string
	Owner    user
	Private  *bool
	Fork     *bool
	Size     int64
	PushedAt time.Time `json:"pushed_at"`
}

// A pullRequest has authored events or one review of someone else's PR.
type pullRequest struct{ opened, merged, reviewed time.Time }

func newClient(opts Options) client {
	token := opts.PersonalToken
	if token == "" {
		token = opts.ActionsToken
	}
	return client{
		account: opts.Account,
		token:   token,
		private: opts.PersonalToken != "",
		http: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Keep request URLs and response details out of public CI logs.
func (a client) get(ctx context.Context, path string, dst any) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+path, nil)
	if err != nil {
		return false, errors.New("invalid GitHub request")
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	res, err := a.http.Do(req)
	if err != nil {
		return false, githubIOError(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.Header.Get("X-RateLimit-Remaining") == "0" {
			return false, errors.New("GitHub rate limit exhausted; retry after reset")
		}
		switch res.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
			return false, fmt.Errorf("GitHub returned HTTP %d; check GitHub access and token permissions", res.StatusCode)
		}
		return false, fmt.Errorf("GitHub returned HTTP %d", res.StatusCode)
	}
	const maxPage = 32 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPage+1))
	if err != nil {
		return false, githubIOError(err)
	}
	if len(data) > maxPage || bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, dst) != nil {
		return false, errors.New("invalid or incomplete GitHub response")
	}
	return strings.Contains(res.Header.Get("Link"), `rel="next"`), nil
}

func githubIOError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("GitHub request timed out: %w", context.DeadlineExceeded)
	default:
		return errors.New("GitHub request failed; check network connectivity")
	}
}

// pages stops when visit returns true. It never sends credentials to a Link URL.
func pages[T any](ctx context.Context, a client, path string, visit func(T) (bool, error)) error {
	for page := 1; ; page++ {
		var items []T
		more, err := a.get(ctx, fmt.Sprintf("%s&page=%d", path, page), &items)
		if err != nil {
			return err
		}
		for _, item := range items {
			done, err := visit(item)
			if done || err != nil {
				return err
			}
		}
		if !more {
			return nil
		}
		if len(items) == 0 {
			return errors.New("empty GitHub page with more results")
		}
	}
}

var login = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
var repoName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func (a client) personal(owner user) bool {
	return owner.Type == "User" && strings.EqualFold(owner.Login, a.account)
}

func (a client) repositories(ctx context.Context) ([]repository, error) {
	if !login.MatchString(a.account) {
		return nil, errors.New("invalid account")
	}
	path := "/users/" + a.account + "/repos?type=owner"
	if a.private {
		var me user
		if _, err := a.get(ctx, "/user", &me); err != nil {
			return nil, fmt.Errorf("verify PROFILE_TOKEN: %w", err)
		}
		if !a.personal(me) {
			return nil, errors.New("PROFILE_TOKEN does not belong to configured personal account")
		}
		path = "/user/repos?affiliation=owner"
	}
	var repos []repository
	seen := map[string]bool{}
	err := pages(ctx, a, path+"&per_page=100", func(r repository) (bool, error) {
		if !a.personal(r.Owner) || r.Private == nil || r.Fork == nil || (*r.Private && !a.private) {
			return false, errors.New("unexpected repository scope")
		}
		if *r.Fork {
			return false, nil
		}
		if !repoName.MatchString(r.Name) || r.Name == "." || r.Name == ".." {
			return false, errors.New("invalid repository name")
		}
		name := strings.ToLower(r.Name)
		if !seen[name] {
			repos = append(repos, r)
			seen[name] = true
		}
		return false, nil
	})
	return repos, err
}

func (a client) forRepository(r repository) client {
	// The workflow token could still read its own repository if it becomes private after discovery.
	if !a.private && strings.EqualFold(r.Name, a.account) {
		a.token = ""
	}
	return a
}

func (a client) target(r repository) cloneTarget {
	target := cloneTarget{url: "https://github.com/" + a.account + "/" + r.Name + ".git", sizeKiB: r.Size}
	if a.private && *r.Private {
		target.token = a.token
	}
	return target
}

func (a client) path(r repository) string { return "/repos/" + a.account + "/" + r.Name }

func (a client) authored(ctx context.Context, r repository, sha string) (bool, error) {
	var commits []struct {
		SHA    string
		Author user
	}
	_, err := a.get(ctx, a.path(r)+"/commits?per_page=1&sha="+sha, &commits)
	if err != nil {
		return false, fmt.Errorf("resolve commit author: %w", err)
	}
	if len(commits) != 1 || commits[0].SHA != sha {
		return false, errors.New("missing author lookup result")
	}
	return strings.EqualFold(commits[0].Author.Login, a.account), nil
}

func (a client) pullRequests(ctx context.Context, r repository, start, end time.Time, visit func(pullRequest)) error {
	type pull struct {
		Number  int
		User    user
		Updated time.Time `json:"updated_at"`
		Created time.Time `json:"created_at"`
		Merged  time.Time `json:"merged_at"`
	}
	base := a.path(r) + "/pulls"
	seen := map[int]bool{}
	err := pages(ctx, a, base+"?state=all&sort=updated&direction=desc&per_page=100", func(p pull) (bool, error) {
		if p.Updated.IsZero() || p.Created.IsZero() || p.Number <= 0 {
			return false, errors.New("incomplete pull request")
		}
		if dateKey(p.Updated.In(end.Location())).Before(start) {
			return true, nil
		}
		// A PR updated during pagination can appear on more than one page.
		if seen[p.Number] || p.Created.After(end) {
			return false, nil
		}
		seen[p.Number] = true
		if strings.EqualFold(p.User.Login, a.account) {
			visit(pullRequest{opened: p.Created, merged: p.Merged})
			return false, nil
		}
		path := fmt.Sprintf("%s/%d/reviews?per_page=100", base, p.Number)
		if err := a.review(ctx, path, start, end, visit); err != nil {
			return false, fmt.Errorf("list reviews: %w", err)
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("collect pull requests: %w", err)
	}
	return nil
}

func (a client) review(ctx context.Context, path string, start, end time.Time, visit func(pullRequest)) error {
	type review struct {
		User      user
		Submitted time.Time `json:"submitted_at"`
	}
	return pages(ctx, a, path, func(v review) (bool, error) {
		if !strings.EqualFold(v.User.Login, a.account) || !inWindow(v.Submitted, start, end) {
			return false, nil
		}
		visit(pullRequest{reviewed: v.Submitted})
		return true, nil // Count PRs reviewed, not review submissions.
	})
}
