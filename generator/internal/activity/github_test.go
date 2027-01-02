package activity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestDiscoveryTimeout(t *testing.T) {
	opts := Options{Account: "alice", ActivityWindow: Year, Now: time.Now()}
	api := newClient(opts)
	api.http.Transport = transport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("sensitive diagnostic: %w", context.DeadlineExceeded)
	})
	_, err := collect(t.Context(), opts, api)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a deadline error, got %v", err)
	}
	if !strings.Contains(err.Error(), "discover repositories") || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("expected a safe discovery error, got %q", err)
	}
}

func TestRepositoryScope(t *testing.T) {
	for _, tc := range []struct {
		name, token, owner string
		private, wantErr   bool
	}{
		{"public", "", "alice", false, false},
		{"reject private without personal token", "", "alice", true, true},
		{"personal private", "secret", "alice", true, false},
		{"reject organization", "secret", "company", true, true},
		{"wrong token owner", "wrong", "alice", true, true},
		{"expired token", "expired", "alice", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newClient(Options{Account: "alice", PersonalToken: tc.token, ActionsToken: "public-runner"})
			a.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/user" {
					switch tc.token {
					case "expired":
						return response(401, "secret reply"), nil
					case "wrong":
						return response(200, `{"login":"bob"}`), nil
					}
					return response(200, `{"login":"Alice","type":"User"}`), nil
				}
				if tc.token == "" {
					if r.URL.Path != "/users/alice/repos" || r.URL.Query().Get("type") != "owner" || r.Header.Get("Authorization") != "Bearer public-runner" {
						t.Fatalf("wrong public scope: %s", r.URL)
					}
				} else if r.URL.Path != "/user/repos" || r.URL.Query().Get("affiliation") != "owner" || r.Header.Get("Authorization") != "Bearer secret" {
					t.Fatalf("wrong private scope: %s", r.URL)
				}
				if r.URL.Query().Get("page") == "1" {
					res := response(200, `[{"name":"Alice","owner":{"login":"alice","type":"User"},"fork":false,"private":false}]`)
					res.Header.Set("Link", `<https://not-github.invalid>; rel="next"`)
					return res, nil
				}
				if r.URL.Host != "api.github.com" {
					t.Fatal("followed untrusted pagination target")
				}
				return response(200, fmt.Sprintf(`[{"name":"private-name","owner":{"login":%q,"type":"User"},"fork":false,"private":%t}]`, tc.owner, tc.private)), nil
			})
			repos, err := a.repositories(t.Context())
			if (err != nil) != tc.wantErr {
				t.Fatalf("error: %v", err)
			}
			if err != nil {
				if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "private-name") {
					t.Fatal("error leaked private information")
				}
			} else if len(repos) != 2 || repos[0].Name != "Alice" || repos[1].Name != "private-name" {
				t.Fatalf("unexpected scope: %+v", repos)
			}
		})
	}
}

func TestProfileRepositoryPublicReadsAreAnonymous(t *testing.T) {
	opts := Options{Account: "alice", ActionsToken: "runner", ActivityWindow: Year, Now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	api := newClient(opts)
	api.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/users/alice/repos":
			return response(200, `[{"owner":{"login":"alice","type":"User"},"name":"alice","private":false,"fork":false,"pushed_at":"2024-01-01T00:00:00Z"}]`), nil
		case "/repos/alice/alice/pulls":
			if req.Header.Get("Authorization") != "" {
				t.Error("sent a repository credential for a public-only read")
			}
			return response(200, `[{"number":1,"user":{"login":"alice"},"created_at":"2026-12-20T00:00:00Z","updated_at":"2026-12-21T00:00:00Z","merged_at":"2026-12-21T00:00:00Z"}]`), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL)
			return nil, nil
		}
	})
	r, err := collect(t.Context(), opts, api)
	if err != nil {
		t.Fatal(err)
	}
	if r.PRsMerged != 1 {
		t.Fatalf("profile repository contributed %d merged PRs, want 1", r.PRsMerged)
	}
}

func TestRejectUnexpectedDiscovery(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"matching organization", `[{"owner":{"login":"alice","type":"Organization"},"name":"test","fork":false,"private":false}]`},
		{"missing visibility", `[{"owner":{"login":"alice","type":"User"},"name":"test","fork":false}]`},
		{"missing fork status", `[{"owner":{"login":"alice","type":"User"},"name":"test","private":false}]`},
		{"truncated page", `[{"owner":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{Account: "alice", ActivityWindow: Year, Now: time.Now()}
			api := newClient(opts)
			api.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path != "/users/alice/repos" {
					t.Fatal("collection proceeded beyond discovery")
				}
				return response(200, tc.body), nil
			})
			if _, err := collect(t.Context(), opts, api); err == nil {
				t.Fatal("accepted invalid discovery")
			}
		})
	}
}

func TestForksSkippedBeforeCollection(t *testing.T) {
	opts := Options{Account: "alice", ActivityWindow: Year, Now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	api := newClient(opts)
	api.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/users/alice/repos" {
			t.Fatal("attempted to collect activity from a fork")
		}
		return response(200, `[{"owner":{"login":"alice","type":"User"},"name":"fork","private":false,"fork":true,"pushed_at":"2026-12-27T00:00:00Z"}]`), nil
	})
	t.Setenv("PATH", t.TempDir()) // No git or df: any clone attempt fails the test.
	if _, err := collect(t.Context(), opts, api); err != nil {
		t.Fatal(err)
	}
}

func TestPullsByEventDate(t *testing.T) {
	o := Options{Account: "alice", ActivityWindow: "12mo", Now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	a := newClient(o)
	a.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/users/alice/repos":
			return response(200, `[{"name":"code","owner":{"login":"alice","type":"User"},"fork":false,"private":false,"pushed_at":"2024-01-01T00:00:00Z"}]`), nil
		case "/repos/alice/code/pulls":
			return response(200, `[
   {"number":1,"user":{"login":"bob"},"created_at":"2024-01-01T00:00:00Z","updated_at":"2026-12-20T00:00:00Z"},
   {"number":2,"user":{"login":"alice"},"created_at":"2024-01-01T00:00:00Z","updated_at":"2026-12-20T00:00:00Z","merged_at":"2026-12-20T00:00:00Z"},
   {"number":3,"user":{"login":"alice"},"created_at":"2026-12-18T00:00:00Z","updated_at":"2026-12-18T00:00:00Z"}]`), nil
		case "/repos/alice/code/pulls/1/reviews":
			return response(200, `[
   {"user":{"login":"alice"},"submitted_at":"2024-01-01T00:00:00Z"},
   {"user":{"login":"alice"},"submitted_at":"2026-12-18T00:00:00Z"},
   {"user":{"login":"alice"},"submitted_at":"2026-12-19T00:00:00Z"}]`), nil
		default:
			t.Fatalf("unexpected call: %s", r.URL)
			return nil, nil
		}
	})
	r, err := collect(t.Context(), o, a)
	if err != nil {
		t.Fatal(err)
	}
	if r.PRsMerged != 1 || r.PeakPRsOpened != 1 || r.PRsReviewed != 1 {
		t.Fatalf("got %+v", r)
	}
}

func TestRepeatedPullsAcrossPages(t *testing.T) {
	opts := Options{Account: "alice", ActivityWindow: Year, Now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	api := newClient(opts)
	var pages, reviews int
	api.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/users/alice/repos":
			return response(200, `[{"name":"code","owner":{"type":"User","login":"alice"},"fork":false,"private":false,"pushed_at":"2024-01-01T00:00:00Z"}]`), nil
		case "/repos/alice/code/pulls":
			pages++
			res := response(200, `[
 {"number":1,"user":{"login":"alice"},"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-02T00:00:00Z","merged_at":"2026-12-02T00:00:00Z"},
 {"number":2,"user":{"login":"bob"},"created_at":"2024-01-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}]`)
			if pages == 1 {
				res.Header.Set("Link", `<https://api.github.com/next>; rel="next"`)
			}
			return res, nil
		case "/repos/alice/code/pulls/2/reviews":
			reviews++
			return response(200, `[{"user":{"login":"alice"},"submitted_at":"2026-12-01T00:00:00Z"}]`), nil
		default:
			t.Fatalf("unexpected request: %s", r.URL)
			return nil, nil
		}
	})
	r, err := collect(t.Context(), opts, api)
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 || reviews != 1 {
		t.Fatalf("%d pages, %d review requests", pages, reviews)
	}
	if r.PRsMerged != 1 || r.PeakPRsOpened != 1 || r.PRsReviewed != 1 {
		t.Fatalf("duplicate counts: %+v", r)
	}
}
