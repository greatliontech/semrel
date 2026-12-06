package cmd

import (
	"bytes"
	"io"
	"os"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/greatliontech/semrel/internal/repository"
	"github.com/greatliontech/semrel/pkg/semrel"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()

	fn()
	_ = w.Close()
	out := <-done
	_ = r.Close()
	return out
}

func countTags(t *testing.T, r *git.Repository) int {
	t.Helper()
	iter, err := r.Tags()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := iter.ForEach(func(_ *plumbing.Reference) error {
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestRootDryRunDoesNotCreateTag(t *testing.T) {
	r, err := git.Init(memory.NewStorage(), memfs.New())
	if err != nil {
		t.Fatal(err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	f, err := wt.Filesystem.Create("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte("hello"))
	_ = f.Close()
	if _, err := wt.Add("a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Commit("feat: initial", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com", When: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	// Case 1: createTag/pushTag enabled solely via config.
	cfgWithCreate, err := semrel.NewConfig(
		semrel.WithDevelopment(),
		semrel.WithPrefix("v"),
		semrel.WithCreateTag(),
		semrel.WithPushTag(),
		semrel.WithMinorTypes("feat"),
		semrel.WithPatchTypes("fix"),
	)
	if err != nil {
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() {
		cli, err := New(repository.New(r, "/tmp/test"), cfgWithCreate, "0.7.1")
		if err != nil {
			t.Fatal(err)
		}
		cli.cmd.SetArgs([]string{"--dry-run"})
		code = cli.Execute()
	})
	if code != ExitSuccess {
		t.Fatalf("config createTag --dry-run: expected exit 0, got %d", code)
	}
	if out != "v0.1.0\n" {
		t.Fatalf("config createTag --dry-run: expected stdout %q, got %q", "v0.1.0\n", out)
	}
	if n := countTags(t, r); n != 0 {
		t.Fatalf("config createTag --dry-run: expected 0 tags, got %d", n)
	}

	// Case 2: --create-tag --push-tag enabled solely via CLI flags (config flags off).
	cfgNoCreate, err := semrel.NewConfig(
		semrel.WithDevelopment(),
		semrel.WithPrefix("v"),
		semrel.WithMinorTypes("feat"),
		semrel.WithPatchTypes("fix"),
	)
	if err != nil {
		t.Fatal(err)
	}
	out2 := captureStdout(t, func() {
		cli2, err := New(repository.New(r, "/tmp/test"), cfgNoCreate, "0.7.1")
		if err != nil {
			t.Fatal(err)
		}
		cli2.cmd.SetArgs([]string{"--create-tag", "--push-tag", "--dry-run"})
		code = cli2.Execute()
	})
	if code != ExitSuccess {
		t.Fatalf("flag --create-tag --dry-run: expected exit 0, got %d", code)
	}
	if out2 != "v0.1.0\n" {
		t.Fatalf("flag --create-tag --dry-run: expected stdout %q, got %q", "v0.1.0\n", out2)
	}
	if n := countTags(t, r); n != 0 {
		t.Fatalf("flag --create-tag --dry-run: expected 0 tags, got %d", n)
	}
}
