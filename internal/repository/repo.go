package repository

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"

	"github.com/Masterminds/semver/v3"
	mapset "github.com/deckarep/golang-set/v2"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/greatliontech/semrel/pkg/semrel"
)

func Open() (*Repo, error) {
	// Get the current directory
	currentDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("could not get cwd: %w", err)
	}

	// Search for the .git directory
	gitDir, err := findGitDir(currentDir)
	if err != nil {
		return nil, fmt.Errorf("could not find .git directory: %w", err)
	}

	// open repository
	r, err := git.PlainOpen(gitDir)
	if err != nil {
		return nil, fmt.Errorf("could not open repository: %w", err)
	}

	return New(r, filepath.Dir(gitDir)), nil
}

type Repo struct {
	repo *git.Repository
	root string
}

func New(repo *git.Repository, root string) *Repo {
	return &Repo{repo: repo, root: root}
}

func (r *Repo) Root() string {
	return r.root
}

func (r *Repo) Head() (plumbing.Hash, error) {
	ref, err := r.repo.Head()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	return ref.Hash(), nil
}

func (r *Repo) Commits(from, to plumbing.Hash) ([]*semrel.Commit, error) {
	// get the commit log iterator
	citr, err := r.repo.Log(&git.LogOptions{
		From:  from,
		Order: git.LogOrderCommitterTime,
	})
	if err != nil {
		slog.Error("could not get commit log", "error", err)
		return nil, err
	}

	errBreak := errors.New("break")
	commits := []*semrel.Commit{}
	err = citr.ForEach(func(c *object.Commit) error {
		if c.Hash == to {
			return errBreak
		}
		cmt, err := semrel.ParseCommitMessage(c.Message)
		if err != nil {
			if err == semrel.ErrNotConventionalCommit {
				return nil
			}
			return err
		}
		commits = append(commits, cmt)
		return nil
	})
	if err != nil && err != errBreak {
		slog.Error("could not iterate over commits", "error", err)
		return nil, err
	}

	return commits, nil
}

var emptyVersion = semver.New(0, 0, 0, "", "")

type versionReference struct {
	ver *semver.Version
	ref *plumbing.Reference
}

const maxTagPeelDepth = 16

// peelTagCommit resolves lightweight, annotated, signed, symbolic, and chained
// tags to their underlying commit hash. It returns ok=false when the tag is
// broken, cyclic, zero-hash, targets a non-commit object (such as a blob or
// tree), or exceeds maxTagPeelDepth.
func (r *Repo) peelTagCommit(ref *plumbing.Reference) (plumbing.Hash, bool, error) {
	if ref.Type() == plumbing.SymbolicReference {
		resolved, err := r.repo.Reference(ref.Name(), true)
		if err != nil {
			if errors.Is(err, plumbing.ErrReferenceNotFound) || errors.Is(err, storer.ErrMaxResolveRecursion) {
				return plumbing.ZeroHash, false, nil
			}
			return plumbing.ZeroHash, false, err
		}
		ref = resolved
	}

	cur := ref.Hash()
	for depth := 0; depth < maxTagPeelDepth; depth++ {
		if cur.IsZero() {
			return plumbing.ZeroHash, false, nil
		}
		enc, err := r.repo.Storer.EncodedObject(plumbing.AnyObject, cur)
		if err != nil {
			if errors.Is(err, plumbing.ErrObjectNotFound) {
				if depth > 0 {
					// A tag object declared TargetType TagObject, but the target tag is missing.
					return plumbing.ZeroHash, false, nil
				}
				// Preserve shallow-clone behavior where a lightweight tag's commit is not fetched.
				return cur, true, nil
			}
			return plumbing.ZeroHash, false, err
		}

		switch enc.Type() {
		case plumbing.CommitObject:
			if depth > 0 {
				// Prior tag claimed TargetType TagObject, not CommitObject.
				return plumbing.ZeroHash, false, nil
			}
			return cur, true, nil
		case plumbing.TagObject:
			tagObj, err := object.DecodeTag(r.repo.Storer, enc)
			if err != nil {
				return plumbing.ZeroHash, false, err
			}
			if tagObj.Target.IsZero() {
				return plumbing.ZeroHash, false, nil
			}
			switch tagObj.TargetType {
			case plumbing.CommitObject:
				return tagObj.Target, true, nil
			case plumbing.TagObject:
				cur = tagObj.Target
				continue
			default:
				return plumbing.ZeroHash, false, nil
			}
		default:
			return plumbing.ZeroHash, false, nil
		}
	}
	return plumbing.ZeroHash, false, nil
}

func (r *Repo) CurrentVersion(currentBranchOnly bool) (*semver.Version, *plumbing.Reference, error) {
	currentBranchRefs := mapset.NewSet[plumbing.Hash]()

	if currentBranchOnly {
		head, err := r.repo.Head()
		if err != nil {
			return nil, nil, err
		}
		litr, err := r.repo.Log(&git.LogOptions{
			From:  head.Hash(),
			Order: git.LogOrderCommitterTime,
		})
		if err != nil {
			return nil, nil, err
		}
		err = litr.ForEach(func(c *object.Commit) error {
			currentBranchRefs.Add(c.Hash)
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}

	// get the tag iterator
	titr, err := r.repo.Tags()
	if err != nil {
		return nil, nil, err
	}
	versions := []versionReference{}

	err = titr.ForEach(func(ref *plumbing.Reference) error {
		ver, err := semver.NewVersion(ref.Name().Short())
		if err != nil {
			return nil
		}
		commitHash, ok, err := r.peelTagCommit(ref)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		if currentBranchOnly && !currentBranchRefs.Contains(commitHash) {
			return nil
		}
		versions = append(versions, versionReference{
			ver: ver,
			ref: plumbing.NewHashReference(ref.Name(), commitHash),
		})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	// sort the versions in descending order
	sort.Slice(versions, func(i, j int) bool {
		v1 := versions[i].ver
		v2 := versions[j].ver
		return v2.LessThan(v1)
	})
	if len(versions) == 0 {
		return emptyVersion, nil, nil
	}
	return versions[0].ver, versions[0].ref, nil
}

func (r *Repo) CreateTag(tag string, commit plumbing.Hash, push bool, auth transport.AuthMethod) error {
	_, err := r.repo.CreateTag(tag, commit, nil)
	if err != nil {
		return err
	}

	if push {
		refSpecStr := fmt.Sprintf("refs/tags/%s:refs/tags/%s", tag, tag)
		refSpec := config.RefSpec(refSpecStr)

		return r.repo.Push(&git.PushOptions{
			RefSpecs: []config.RefSpec{
				refSpec,
			},
			Auth: auth,
		})
	}

	return err
}
