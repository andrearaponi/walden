package release

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/shell"
)

func ownerPath(name string) string { return ".walden/specs/" + name + "/requirements.md" }
func ownerBytes(t *testing.T, root, name string) []byte {
	b, err := os.ReadFile(filepath.Join(root, ownerPath(name)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func assertBound(t *testing.T, r ReleaseReport, pass bool, paths ...string) {
	t.Helper()
	var got []string
	for _, input := range r.Inputs {
		if strings.HasSuffix(input.Path, "/requirements.md") {
			got = append(got, input.Path)
		}
	}
	if r.CertifiedCommit == "" || r.CommittedInputBinding != "matched" || r.Releasable() != pass || !slices.Equal(got, paths) {
		t.Fatalf("binding %v want %v: %v", got, paths, r)
	}
}
func assertMismatch(t *testing.T, r ReleaseReport, path, state string) {
	t.Helper()
	for _, in := range r.Inputs {
		if in.Path == path && in.State == state && r.CommittedInputBinding == "blocked" && slices.Contains(r.WorktreeBlockers, inputBlocker(in)) {
			return
		}
	}
	t.Fatalf("want blocked %s %s, got %v %v", path, state, r.Inputs, r.WorktreeBlockers)
}
func assertClean(t *testing.T, root string) {
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Fatalf("status %s %v", out, err)
	}
}
func TestSupersessionIntegrityInputs(t *testing.T) {
	// git hash-object --stdin, in SHA-1 and SHA-256 repositories.
	for _, oid := range []string{"9daeafb9864cf43055ae93beb0afd6c7d144bfa4", "999f24152159e51756a944d32257bf22080ff8608fff87ca9a4a823764e13dbe"} {
		if !sameBlob([]byte("test\n"), oid) || sameBlob([]byte("test"), oid) {
			t.Fatal(oid)
		}
	}
	a, b, d, z := ownerPath("alpha"), ownerPath("beta"), ownerPath("delta"), ownerPath("zeta")
	t.Run("indirect", func(t *testing.T) {
		base := ownershipRepo(t)
		root := filepath.Join(base, "sub")
		addOwner(t, root, "alpha")
		addOwner(t, root, "beta", "alpha")
		addOwner(t, root, "delta", "beta")
		addOwner(t, root, "other")
		commitOwnership(t, base)
		write(t, base, ".git/info/exclude", "/sub/.walden/specs/scratch/\n")
		addOwner(t, root, "scratch")
		assertClean(t, base)
		assertBound(t, ownershipGate(t, root, "alpha", true), true, a, b, d)
	})
	ring := func(t *testing.T) string {
		root := ownershipRepo(t)
		addOwner(t, root, "alpha", "beta")
		addOwner(t, root, "beta", "alpha")
		return root
	}
	t.Run("ignored rescue", func(t *testing.T) {
		root := ring(t)
		commitOwnership(t, root)
		assertBound(t, ownershipGate(t, root, "alpha", true), false, a, b)
		write(t, root, ".git/info/exclude", "/.walden/specs/delta/\n")
		addOwner(t, root, "delta", "alpha")
		assertClean(t, root)
		if !ownershipGate(t, root, "beta", false).Releasable() {
			t.Fatal("no local exemption")
		}
		r := ownershipGate(t, root, "beta", true)
		assertMismatch(t, r, d, "missing")
		if r.BlockerCount() != 1 || r.Features[0].Evidence[0].SupersededBy[0].By != "alpha" {
			t.Fatal(r)
		}
		write(t, root, ".git/info/exclude", "")
		commitOwnership(t, root)
		assertBound(t, ownershipGate(t, root, "beta", true), true, b, a, d)
	})
	for _, mode := range []string{"capture", "metadata"} {
		t.Run(mode, func(t *testing.T) {
			root := ring(t)
			addOwner(t, root, "delta")
			commitOwnership(t, root)
			alt := ownershipRepo(t)
			addOwner(t, alt, "delta", "alpha")
			if mode == "metadata" {
				root = alt
				addOwner(t, root, "alpha")
				commitOwnership(t, root)
			}
			data := ownerBytes(t, alt, "delta")
			if mode == "metadata" {
				data = []byte(strings.Replace(string(data), "last_modified: ", "last_modified:  ", 1))
			}
			old := readInputFile
			t.Cleanup(func() { readInputFile = old })
			count := 0
			readInputFile = func(path string) ([]byte, error) {
				if strings.HasSuffix(filepath.ToSlash(path), d) {
					count++
					if count == 1 {
						return data, nil
					}
				}
				return old(path)
			}
			assertClean(t, root)
			r := ownershipGate(t, root, "alpha", true)
			assertMismatch(t, r, d, "different")
			if count != 1 || r.BlockerCount() != 1 || r.Features[0].Evidence[0].SupersededBy[0].By != "delta" {
				t.Fatal(count, r)
			}
		})
	}
	hide := func(t *testing.T, root, path string) {
		t.Helper()
		gitIn(t, root, "update-index", "--skip-worktree", path)
		if err := os.Remove(filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("unrelated hidden declarations", func(t *testing.T) {
		root := ownershipRepo(t)
		addOwner(t, root, "alpha")
		addOwner(t, root, "beta", "alpha")
		addOwner(t, root, "outside")
		addOwner(t, root, "other", "outside")
		write(t, root, ownerPath("draft"), ownerRequirements("Replace", "alpha"))
		addFeature(t, root, "qualifier", ownerRequirements("Qualify", "alpha"), certifiableDesign(""), certifiableTasks())
		commitOwnership(t, root)

		for _, name := range []string{"other", "draft", "qualifier"} {
			hide(t, root, ownerPath(name))
		}
		assertClean(t, root)
		assertBound(t, ownershipGate(t, root, "alpha", true), true, a, b)
	})
	for _, mode := range []string{"hidden", "drift", "symlink", "read", "blob", "inventory", "mode"} {
		t.Run(mode, func(t *testing.T) {
			root := ownershipRepo(t)
			addOwner(t, root, "alpha", "beta", "zeta")
			addOwner(t, root, "beta", "alpha")
			addOwner(t, root, "zeta")
			addOwner(t, root, "other")
			commitOwnership(t, root)
			hide(t, root, ownerPath("other"))
			assertClean(t, root)
			assertBound(t, ownershipGate(t, root, "zeta", true), false, z, a, b)
			path, state := b, "unreadable"
			oldRead, oldGit := readInputFile, gitRunner
			restore := func() { readInputFile, gitRunner = oldRead, oldGit }
			t.Cleanup(restore)
			switch mode {
			case "hidden", "blob":
				hide(t, root, b)
				if mode == "hidden" {
					state = "missing"
				}
			case "drift":
				gitIn(t, root, "update-index", "--assume-unchanged", b)
				alt := ownershipRepo(t)
				addOwner(t, alt, "beta")
				write(t, root, b, string(ownerBytes(t, alt, "beta")))
				state = "different"
			case "symlink":
				data := ownerBytes(t, root, "beta")
				hide(t, root, b)
				dst := filepath.Join(t.TempDir(), "requirements.md")
				if err := os.WriteFile(dst, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(dst, filepath.Join(root, b)); err != nil {
					t.Fatal(err)
				}
			case "read":
				readInputFile = func(p string) ([]byte, error) {
					if strings.HasSuffix(filepath.ToSlash(p), b) {
						return nil, errors.New("read failed")
					}
					return oldRead(p)
				}
			case "inventory":
				path = ".walden/specs"
				state = "unreadable"
			case "mode":
				state = "unsupported-kind"
			}
			if mode == "inventory" || mode == "blob" || mode == "mode" {
				oid, err := exec.Command("git", "-C", root, "rev-parse", "HEAD:"+b).Output()
				if err != nil {
					t.Fatal(err)
				}
				gitRunner = integrityGitRunner(func(ctx context.Context, name string, args ...string) (shell.Response, error) {
					last := args[len(args)-1]
					if mode == "inventory" && last == ".walden/specs" || mode == "blob" && last == strings.TrimSpace(string(oid)) {
						return shell.Response{ExitCode: 1}, nil
					}
					res, err := oldGit.Run(ctx, name, args...)
					if mode == "mode" && last == b {
						res.Stdout = strings.Replace(res.Stdout, "100644", "120000", 1)
					}
					return res, err
				})
			}
			assertClean(t, root)
			if mode == "hidden" || mode == "drift" || mode == "read" || mode == "blob" {
				if !ownershipGate(t, root, "zeta", false).Releasable() {
					t.Fatal("expected local route")
				}
			}
			r := ownershipGate(t, root, "zeta", true)
			assertMismatch(t, r, path, state)
			if mode != "inventory" && mode != "mode" && (r.BlockerCount() != 1 || r.Features[0].Evidence[0].State != "superseded") {
				t.Fatal(r)
			}
			restore()
			if mode == "hidden" || mode == "drift" || mode == "blob" || mode == "symlink" {
				gitIn(t, root, "update-index", "--no-skip-worktree", b)
				gitIn(t, root, "update-index", "--no-assume-unchanged", b)
				gitIn(t, root, "checkout", "HEAD", "--", b)
			}
			assertBound(t, ownershipGate(t, root, "zeta", true), false, z, a, b)
		})
	}
}
