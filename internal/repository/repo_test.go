package repository

import (
	"math/rand"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/greatliontech/semrel/pkg/semrel"
)

var letters = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")

func randString(n int) string {
	b := make([]rune, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

type testCommit struct {
	msg string
	tag string
}

func testRepo(cms []testCommit) (*git.Repository, error) {
	s := memory.NewStorage()
	f := memfs.New()

	r, err := git.Init(s, f)
	if err != nil {
		return nil, err
	}

	w, err := r.Worktree()
	if err != nil {
		return nil, err
	}

	for _, cm := range cms {
		file, err := f.Create(randString(10))
		if err != nil {
			return nil, err
		}
		_, err = file.Write([]byte("test content"))
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
		_, err = w.Add(file.Name())
		if err != nil {
			return nil, err
		}
		commit, err := w.Commit(cm.msg, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "John Doe",
				Email: "john@doe.org",
				When:  time.Now(),
			},
		})
		if err != nil {
			return nil, err
		}
		if cm.tag != "" {
			_, err = r.CreateTag(cm.tag, commit, nil)
			if err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

func TestCommits(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: ""},
		{msg: "fix: bug", tag: ""},
		{msg: "feat: new feature", tag: ""},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	commits, err := repo.Commits(plumbing.ZeroHash, plumbing.ZeroHash)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("expected 2 commits, got %d", len(commits))
	}
	expected := []*semrel.Commit{
		{Type: "feat"},
		{Type: "fix"},
	}
	for i, c := range commits {
		if c.Type != expected[i].Type {
			t.Fatalf("expected %s, got %s", expected[i].Type, c.Type)
		}
	}
}

func TestCurrentVersionWithMultipleTags(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: "v0.1.0"},
		{msg: "fix: bug", tag: "v0.1.1"},
		{msg: "feat: new feature", tag: "v0.2.0"},
		{msg: "fix: another bug", tag: "v0.2.1"},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	ver, ref, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "0.2.1" {
		t.Errorf("expected version 0.2.1, got %s", ver.String())
	}
	if ref == nil {
		t.Error("expected non-nil reference")
	}
}

func TestCurrentVersionWithNonSemverTags(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: "v1.0.0"},
		{msg: "fix: bug", tag: "release-2023"},
		{msg: "feat: feature", tag: "v1.1.0"},
		{msg: "fix: another", tag: "not-a-version"},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	ver, _, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "1.1.0" {
		t.Errorf("expected version 1.1.0, got %s", ver.String())
	}
}

func TestCurrentVersionEmptyRepo(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: ""},
		{msg: "fix: bug", tag: ""},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	ver, ref, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "0.0.0" {
		t.Errorf("expected version 0.0.0, got %s", ver.String())
	}
	if ref != nil {
		t.Error("expected nil reference for repo with no tags")
	}
}

func TestCurrentVersionSortsCorrectly(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: "v2.0.0"},
		{msg: "fix: bug", tag: "v1.0.0"},
		{msg: "feat: feature", tag: "v1.10.0"},
		{msg: "fix: another", tag: "v1.9.0"},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	ver, _, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "2.0.0" {
		t.Errorf("expected version 2.0.0, got %s", ver.String())
	}
}

func TestHead(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: ""},
		{msg: "fix: bug", tag: ""},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	if head == plumbing.ZeroHash {
		t.Error("expected non-zero hash for head")
	}
}

func TestCreateTag(t *testing.T) {
	commitMessages := []testCommit{
		{msg: "initial", tag: ""},
		{msg: "fix: bug", tag: ""},
	}
	r, err := testRepo(commitMessages)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	err = repo.CreateTag("v1.0.0", head, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ver, _, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", ver.String())
	}
}

func TestRoot(t *testing.T) {
	r, err := testRepo([]testCommit{{msg: "initial", tag: ""}})
	if err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/my/repo/root")
	if repo.Root() != "/my/repo/root" {
		t.Errorf("expected root /my/repo/root, got %s", repo.Root())
	}
}

func TestCurrentVersionPeelsAnnotatedSignedAndChainedTags(t *testing.T) {
	r, err := testRepo([]testCommit{
		{msg: "feat: first feature"},
		{msg: "fix: patch bug"},
	})
	if err != nil {
		t.Fatal(err)
	}
	headRef, err := r.Head()
	if err != nil {
		t.Fatal(err)
	}
	headHash := headRef.Hash()

	sig := &object.Signature{
		Name:  "github-actions[bot]",
		Email: "bot@example.com",
		When:  time.Now(),
	}
	// Signed annotated tag simulating gitsign X.509 CMS signature block.
	annRef, err := r.CreateTag("v0.1.0", headHash, &git.CreateTagOptions{
		Tagger:  sig,
		Message: "Release v0.1.0\n-----BEGIN SIGNED MESSAGE-----\nFAKECMS==\n-----END SIGNED MESSAGE-----\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if annRef.Hash() == headHash {
		t.Fatal("expected annotated tag hash to differ from commit hash")
	}

	// Chained tag object pointing at the annotated tag object.
	chainedObj := &object.Tag{
		Name:       "v0.2.0",
		Tagger:     *sig,
		Message:    "Chained tag",
		TargetType: plumbing.TagObject,
		Target:     annRef.Hash(),
	}
	enc := r.Storer.NewEncodedObject()
	if err := chainedObj.Encode(enc); err != nil {
		t.Fatal(err)
	}
	chainedHash, err := r.Storer.SetEncodedObject(enc)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v0.2.0"), chainedHash)); err != nil {
		t.Fatal(err)
	}

	// Non-commit annotated tag (points to a blob) with higher SemVer must be ignored.
	blobEnc := r.Storer.NewEncodedObject()
	blobEnc.SetType(plumbing.BlobObject)
	w, err := blobEnc.Writer()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("not a commit"))
	_ = w.Close()
	blobHash, err := r.Storer.SetEncodedObject(blobEnc)
	if err != nil {
		t.Fatal(err)
	}
	blobTag := &object.Tag{
		Name:       "v9.9.9",
		Tagger:     *sig,
		Message:    "Blob tag",
		TargetType: plumbing.BlobObject,
		Target:     blobHash,
	}
	blobTagEnc := r.Storer.NewEncodedObject()
	if err := blobTag.Encode(blobTagEnc); err != nil {
		t.Fatal(err)
	}
	blobTagHash, err := r.Storer.SetEncodedObject(blobTagEnc)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.9.9"), blobTagHash)); err != nil {
		t.Fatal(err)
	}

	repo := New(r, "/tmp/test")
	for _, currentBranchOnly := range []bool{false, true} {
		ver, ref, err := repo.CurrentVersion(currentBranchOnly)
		if err != nil {
			t.Fatalf("currentBranchOnly=%v: %v", currentBranchOnly, err)
		}
		if ver.String() != "0.2.0" {
			t.Fatalf("currentBranchOnly=%v: expected 0.2.0, got %s", currentBranchOnly, ver.String())
		}
		if ref == nil || ref.Hash() != headHash {
			t.Fatalf("currentBranchOnly=%v: expected peeled commit %s, got %v", currentBranchOnly, headHash, ref)
		}
		commits, err := repo.Commits(plumbing.ZeroHash, ref.Hash())
		if err != nil {
			t.Fatalf("currentBranchOnly=%v: Commits failed: %v", currentBranchOnly, err)
		}
		if len(commits) != 0 {
			t.Fatalf("currentBranchOnly=%v: expected 0 commits after tag on HEAD, got %d", currentBranchOnly, len(commits))
		}
	}

	// Remove v0.2.0 and verify direct signed annotated tag v0.1.0 peels identically.
	if err := r.Storer.RemoveReference(plumbing.NewTagReferenceName("v0.2.0")); err != nil {
		t.Fatal(err)
	}
	for _, currentBranchOnly := range []bool{false, true} {
		ver, ref, err := repo.CurrentVersion(currentBranchOnly)
		if err != nil {
			t.Fatalf("currentBranchOnly=%v: %v", currentBranchOnly, err)
		}
		if ver.String() != "0.1.0" || ref.Hash() != headHash {
			t.Fatalf("currentBranchOnly=%v: got ver=%s hash=%s, want 0.1.0 @ %s", currentBranchOnly, ver, ref.Hash(), headHash)
		}
	}

	// Verify a tag on a different branch is excluded when currentBranchOnly=true.
	wt, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName("side"),
		Create: true,
	}); err != nil {
		t.Fatal(err)
	}
	sideFile, err := wt.Filesystem.Create("side.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sideFile.Write([]byte("side"))
	_ = sideFile.Close()
	if _, err := wt.Add("side.txt"); err != nil {
		t.Fatal(err)
	}
	sideCommit, err := wt.Commit("feat: side branch", &git.CommitOptions{Author: sig})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateTag("v0.5.0", sideCommit, &git.CreateTagOptions{
		Tagger:  sig,
		Message: "Release v0.5.0",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wt.Checkout(&git.CheckoutOptions{
		Branch: headRef.Name(),
	}); err != nil {
		t.Fatal(err)
	}
	ver, ref, err := repo.CurrentVersion(true)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "0.1.0" || ref.Hash() != headHash {
		t.Fatalf("expected side-branch annotated v0.5.0 excluded; got %s @ %s", ver, ref.Hash())
	}
	verAll, refAll, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if verAll.String() != "0.5.0" || refAll.Hash() != sideCommit {
		t.Fatalf("expected side-branch annotated v0.5.0 included when currentBranchOnly=false; got %s @ %s", verAll, refAll.Hash())
	}
}

func TestCurrentVersionSkipsAnnotatedTagCycle(t *testing.T) {
	r, err := testRepo([]testCommit{{msg: "feat: base"}})
	if err != nil {
		t.Fatal(err)
	}
	headRef, err := r.Head()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateTag("v0.1.0", headRef.Hash(), nil); err != nil {
		t.Fatal(err)
	}
	// Tag referencing itself cannot happen in real Git without SHA-1 collision,
	// so build a chain exceeding maxTagPeelDepth (17 hops) to verify bounded peeling.
	sig := &object.Signature{Name: "t", Email: "t@e", When: time.Now()}
	cur := headRef.Hash()
	targetType := plumbing.CommitObject
	for i := 0; i <= maxTagPeelDepth; i++ {
		obj := &object.Tag{
			Name:       "deep",
			Tagger:     *sig,
			Message:    "hop",
			TargetType: targetType,
			Target:     cur,
		}
		enc := r.Storer.NewEncodedObject()
		if err := obj.Encode(enc); err != nil {
			t.Fatal(err)
		}
		h, err := r.Storer.SetEncodedObject(enc)
		if err != nil {
			t.Fatal(err)
		}
		cur = h
		targetType = plumbing.TagObject
	}
	if err := r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.0.0"), cur)); err != nil {
		t.Fatal(err)
	}
	repo := New(r, "/tmp/test")
	ver, _, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver.String() != "0.1.0" {
		t.Fatalf("expected over-deep tag v9.0.0 skipped, got %s", ver)
	}

	// Exact maxTagPeelDepth (16 hops) must succeed.
	cur16 := headRef.Hash()
	tt := plumbing.CommitObject
	for i := 0; i < maxTagPeelDepth; i++ {
		obj := &object.Tag{
			Name:       "exact",
			Tagger:     *sig,
			Message:    "hop",
			TargetType: tt,
			Target:     cur16,
		}
		enc := r.Storer.NewEncodedObject()
		if err := obj.Encode(enc); err != nil {
			t.Fatal(err)
		}
		h, err := r.Storer.SetEncodedObject(enc)
		if err != nil {
			t.Fatal(err)
		}
		cur16 = h
		tt = plumbing.TagObject
	}
	if err := r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v1.0.0"), cur16)); err != nil {
		t.Fatal(err)
	}
	ver16, ref16, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if ver16.String() != "1.0.0" || ref16.Hash() != headRef.Hash() {
		t.Fatalf("expected 16-hop tag v1.0.0 peeled to %s, got %s @ %v", headRef.Hash(), ver16, ref16)
	}
}

func TestCurrentVersionEdgeTagCases(t *testing.T) {
	r, err := testRepo([]testCommit{
		{msg: "feat: first"},
	})
	if err != nil {
		t.Fatal(err)
	}
	firstRef, err := r.Head()
	if err != nil {
		t.Fatal(err)
	}
	firstHash := firstRef.Hash()
	sig := &object.Signature{Name: "t", Email: "t@e", When: time.Now()}

	// Annotated tag on first commit, then add a second commit to verify mid-history cutoff.
	if _, err := r.CreateTag("v0.1.0", firstHash, &git.CreateTagOptions{
		Tagger:  sig,
		Message: "Release v0.1.0",
	}); err != nil {
		t.Fatal(err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	f, err := wt.Filesystem.Create("next.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte("next"))
	_ = f.Close()
	if _, err := wt.Add("next.txt"); err != nil {
		t.Fatal(err)
	}
	secondHash, err := wt.Commit("fix: after tag", &git.CommitOptions{Author: sig})
	if err != nil {
		t.Fatal(err)
	}

	// Broken/non-commit tags with higher versions that must all be skipped.
	// 1. Lightweight blob tag.
	blobEnc := r.Storer.NewEncodedObject()
	blobEnc.SetType(plumbing.BlobObject)
	bw, _ := blobEnc.Writer()
	_, _ = bw.Write([]byte("blob"))
	_ = bw.Close()
	blobHash, err := r.Storer.SetEncodedObject(blobEnc)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.1.0"), blobHash))

	// 2. ZeroHash loose ref.
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.2.0"), plumbing.ZeroHash))

	// 3. Annotated tag with ZeroHash commit target.
	zeroTag := &object.Tag{Name: "v9.3.0", Tagger: *sig, TargetType: plumbing.CommitObject, Target: plumbing.ZeroHash}
	ztEnc := r.Storer.NewEncodedObject()
	_ = zeroTag.Encode(ztEnc)
	ztHash, _ := r.Storer.SetEncodedObject(ztEnc)
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.3.0"), ztHash))

	// 4. Dangling symbolic tag ref.
	_ = r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.NewTagReferenceName("v9.4.0"), plumbing.NewTagReferenceName("missing")))

	// 5. Self-referential cyclic symbolic tag ref (ErrMaxResolveRecursion).
	_ = r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.NewTagReferenceName("v9.5.0"), plumbing.NewTagReferenceName("v9.5.0")))

	// 6. Chained tag targeting a missing hash at depth > 0.
	missingHash := plumbing.NewHash("1111111111111111111111111111111111111111")
	danglingChain := &object.Tag{Name: "v9.6.0", Tagger: *sig, TargetType: plumbing.TagObject, Target: missingHash}
	dcEnc := r.Storer.NewEncodedObject()
	_ = danglingChain.Encode(dcEnc)
	dcHash, _ := r.Storer.SetEncodedObject(dcEnc)
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.6.0"), dcHash))

	// 7. Chained tag declaring TargetType TagObject but targeting a CommitObject.
	mismatchChain := &object.Tag{Name: "v9.7.0", Tagger: *sig, TargetType: plumbing.TagObject, Target: secondHash}
	mcEnc := r.Storer.NewEncodedObject()
	_ = mismatchChain.Encode(mcEnc)
	mcHash, _ := r.Storer.SetEncodedObject(mcEnc)
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v9.7.0"), mcHash))

	repo := New(r, "/tmp/test")
	ver, ref, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatalf("unexpected error with broken tags present: %v", err)
	}
	if ver.String() != "0.1.0" || ref.Hash() != firstHash {
		t.Fatalf("expected v0.1.0 @ %s, got %s @ %v", firstHash, ver, ref)
	}
	commits, err := repo.Commits(plumbing.ZeroHash, ref.Hash())
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Type != "fix" {
		t.Fatalf("expected 1 fix commit after annotated v0.1.0, got %+v", commits)
	}

	// Valid symbolic tag pointing at annotated v0.1.0 preserves its own tag ref name.
	symName := plumbing.NewTagReferenceName("v0.2.0")
	_ = r.Storer.SetReference(plumbing.NewSymbolicReference(symName, plumbing.NewTagReferenceName("v0.1.0")))
	verSym, refSym, err := repo.CurrentVersion(true)
	if err != nil {
		t.Fatal(err)
	}
	if verSym.String() != "0.2.0" || refSym.Name() != symName || refSym.Hash() != firstHash {
		t.Fatalf("symbolic tag to annotated tag: got %s (%s @ %s), want 0.2.0 (%s @ %s)", verSym, refSym.Name(), refSym.Hash(), symName, firstHash)
	}

	// Shallow-clone un-fetched lightweight tag commit hash is preserved.
	shallowHash := plumbing.NewHash("2222222222222222222222222222222222222222")
	_ = r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName("v0.3.0"), shallowHash))
	verShallow, refShallow, err := repo.CurrentVersion(false)
	if err != nil {
		t.Fatal(err)
	}
	if verShallow.String() != "0.3.0" || refShallow.Hash() != shallowHash {
		t.Fatalf("shallow lightweight tag: got %s @ %s, want 0.3.0 @ %s", verShallow, refShallow.Hash(), shallowHash)
	}
}
