package activity

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTruncatedHistory(t *testing.T) {
	if _, _, err := splitNUL([]byte("truncated"), true); err == nil {
		t.Fatal("accepted incomplete Git stream")
	}
}

func TestPrivateCloneFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	if _, err := exec.LookPath("df"); err != nil {
		t.Fatal(err)
	}
	stub := `#!/bin/sh
case "$*" in *token*|*Authorization*) exit 1;; esac
[ -n "$GIT_CONFIG_VALUE_0" ] || exit 2
for dest do :; done
touch "$(dirname "$dest")/called"
echo 'sensitive Git diagnostic' >&2
exit 3
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	err := withClone(t.Context(), cloneTarget{url: "sensitive", token: "token"}, func(context.Context, string) error { t.Fatal("scanned after failed clone"); return nil })
	if err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("unexpected error: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name() != "called" {
		t.Fatalf("clone not attempted or scratch directory not removed: %v", entries)
	}
}

func TestGitCancellationStopsHelper(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	// EOF after cancellation means the child no longer holds the inherited write end.
	cmd := git(ctx, "-c", "alias.block=!sleep 15 & echo ready; wait", "block")
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := reader.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	pipe := bufio.NewReader(reader)
	if msg, err := pipe.ReadString('\n'); err != nil || msg != "ready\n" {
		t.Fatalf("helper startup: %q %v", msg, err)
	}
	cancel()
	if _, err := pipe.ReadByte(); err != io.EOF {
		t.Fatalf("helper did not release pipe: %v", err)
	}
}

func TestPublicCloneUsesEmptyHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, ".netrc"), []byte("machine example.invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	stub := `#!/bin/sh
for dest do :; done
[ -n "$HOME" ] && [ "$HOME" = "$dest" ] && [ ! -e "$HOME/.netrc" ] && [ -z "$GIT_CONFIG_VALUE_0" ]
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	if err := withClone(t.Context(), cloneTarget{url: "fixture"}, func(context.Context, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
