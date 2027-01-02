package activity

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type cloneTarget struct {
	url     string
	token   string
	sizeKiB int64
}

type revision struct {
	sha, email string
	at         time.Time
}

type fileChange struct {
	path           string
	added, removed int
}

// withClone sets a shared deadline for cloning and scanning, then removes the clone.
func withClone(ctx context.Context, target cloneTarget, scan func(context.Context, string) error) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "profile-")
	if err != nil {
		return errors.New("create repository scratch directory")
	}
	defer func() {
		if os.RemoveAll(dir) != nil && err == nil {
			err = errors.New("clean up scratch repository")
		}
	}()
	free, err := freeKiB(ctx, dir)
	if err != nil {
		return err
	}
	if free < 1<<20 || target.sizeKiB < 0 || target.sizeKiB > (free-(1<<20))/2 {
		return errors.New("insufficient scratch space for repository")
	}
	clone := git(ctx, "clone", "--bare", "--single-branch", "--no-tags", "--config=http.followRedirects=false", target.url, dir)
	// Point HOME at an empty directory so libcurl can't read the user's .netrc.
	clone.Env = append(clone.Env, "HOME="+dir)
	if target.token != "" {
		auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + target.token))
		clone.Env = append(clone.Env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.https://github.com/.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+auth)
	}
	if clone.Run() != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("repository clone failed; check access and disk space")
	}
	return scan(ctx, dir)
}

func freeKiB(ctx context.Context, dir string) (int64, error) {
	cmd := exec.CommandContext(ctx, "df", "-Pk", dir)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
	out, err := cmd.Output()
	_, line, _ := strings.Cut(string(out), "\n")
	fields := strings.Fields(line)
	if err == nil && len(fields) >= 4 {
		if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
			return n, nil
		}
	}
	return 0, errors.New("cannot determine available scratch space")
}

func git(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0"}
	// On cancellation, kill HTTPS helpers too; they inherit the clone credential.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return cmd
}

func readGit(cmd *exec.Cmd, read func(*bufio.Scanner) error) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("open history stream")
	}
	if cmd.Start() != nil {
		return errors.New("start Git history traversal")
	}
	scanner := bufio.NewScanner(out)
	scanner.Split(splitNUL)
	err = read(scanner)
	if err == nil && scanner.Err() != nil {
		err = errors.New("incomplete Git history stream")
	}
	if err != nil {
		_ = out.Close()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	if waitErr != nil {
		return errors.New("Git history traversal failed")
	}
	return nil
}

func splitNUL(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if eof && len(data) > 0 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return 0, nil, nil
}

func commits(ctx context.Context, dir string, visit func(revision) error) error {
	cmd := git(ctx, "-C", dir, "log", "--branches", "--no-merges", "--format=%H %at %ae", "-z")
	return readGit(cmd, func(s *bufio.Scanner) error {
		for s.Scan() {
			fields := strings.SplitN(s.Text(), " ", 3)
			if len(fields) != 3 {
				return errors.New("invalid Git commit record")
			}
			sec, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return errors.New("invalid Git author date")
			}
			rev := revision{sha: fields[0], at: time.Unix(sec, 0), email: strings.ToLower(fields[2])}
			if err := visit(rev); err != nil {
				return err
			}
		}
		return nil
	})
}

// changes removes each revision from selected as it reads its diff and fails if any are missing.
func changes(ctx context.Context, dir string, selected map[string]time.Time, visit func(time.Time, fileChange)) error {
	if len(selected) == 0 {
		return nil
	}
	var hashes strings.Builder
	for sha := range selected {
		hashes.WriteString(sha)
		hashes.WriteByte('\n')
	}
	cmd := git(ctx, "-C", dir, "log", "--no-walk=unsorted", "--stdin", "--find-renames=90%", "-l200", "--no-ext-diff", "--format=commit %H", "--numstat", "-z")
	cmd.Stdin = strings.NewReader(hashes.String())
	return readGit(cmd, func(s *bufio.Scanner) error {
		var at time.Time
		for s.Scan() {
			line := s.Text()
			if sha, ok := strings.CutPrefix(line, "commit "); ok {
				at = selected[sha]
				if at.IsZero() {
					return errors.New("unexpected Git revision")
				}
				delete(selected, sha)
				continue
			}
			change, err := parseChange(line, s)
			if err != nil {
				return err
			}
			if at.IsZero() {
				return errors.New("missing Git revision")
			}
			if change.added+change.removed > 0 {
				visit(at, change)
			}
		}
		if len(selected) != 0 {
			return errors.New("missing Git diffs")
		}
		return nil
	})
}

func parseChange(line string, s *bufio.Scanner) (fileChange, error) {
	fields := strings.SplitN(strings.TrimPrefix(line, "\n"), "\t", 3)
	if len(fields) != 3 {
		return fileChange{}, errors.New("invalid Git change record")
	}
	path := fields[2]
	// Git's -z format puts both rename paths after the empty path field.
	if path == "" {
		if !s.Scan() || !s.Scan() {
			return fileChange{}, errors.New("truncated Git rename")
		}
		path = s.Text()
	}
	if fields[0] == "-" && fields[1] == "-" {
		return fileChange{}, nil // binary
	}
	added, addErr := strconv.Atoi(fields[0])
	removed, removeErr := strconv.Atoi(fields[1])
	if addErr != nil || removeErr != nil || added < 0 || removed < 0 {
		return fileChange{}, errors.New("invalid Git line count")
	}
	return fileChange{path: path, added: added, removed: removed}, nil
}
