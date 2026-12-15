package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func (j journey) gitCalls(run func()) []string {
	t := j.t
	log := filepath.Join(t.TempDir(), "argv")
	t.Setenv("GIT_ARGV_LOG", log)
	remove := gitAhead(t, `printf '%s\t' "$@" >> "$GIT_ARGV_LOG"
printf '\n' >> "$GIT_ARGV_LOG"
exec "$real" "$@"`)
	defer remove()
	run()
	data, err := os.ReadFile(log)
	if err != nil || len(data) == 0 {
		t.Fatal("no git observations", err)
	}
	oid := regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")
	root, err := filepath.EvalSymlinks(j.root)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		args := strings.Split(strings.TrimSuffix(line, "\t"), "\t")
		if len(args) < 4 || args[0] != "--no-optional-locks" || args[1] != "-C" || args[2] != root && args[2] != j.root {
			t.Fatalf("unexpected argv %q root %q", args, j.root)
		}
		for i, arg := range args {
			if oid.MatchString(arg) {
				args[i] = "OID"
			}
		}
		calls = append(calls, strings.Join(args[3:], "\t"))
	}
	return calls
}

func TestSupersessionIntegrityGitCalls(t *testing.T) {
	binary := ownerCLI(t)
	control := map[string][]string{}
	for _, mode := range []string{"free", "ring", "chain"} {
		t.Run(mode, func(t *testing.T) {
			j := ownerFixture(t, binary)
			a, b, g := "", "", ""
			if mode != "free" {
				b = transfer("Replace", "alpha")
				g = transfer("Replace", "beta")
			}
			if mode == "ring" {
				a = transfer("Replace", "gamma")
			}
			j.add("alpha", a)
			j.add("beta", b)
			j.add("gamma", g)
			j.commit()
			compare := func(key, want string, run func()) {
				t.Helper()
				calls := j.gitCalls(run)
				var names []string
				for _, call := range calls {
					cmd, _, _ := strings.Cut(call, "\t")
					names = append(names, cmd)
				}
				if strings.Join(names, ", ") != want {
					t.Fatalf("%s got %v want %s", key, calls, want)
				}
				if mode == "free" {
					control[key] = calls
				} else if !slices.Equal(calls, control[key]) {
					t.Fatalf("%s got %q control %q", key, calls, control[key])
				}
			}
			for _, scope := range []string{"", "alpha"} {
				selected := strings.Fields(scope)
				exit := 1
				if mode == "chain" && scope != "" {
					exit = 0
				}
				release := func(strict bool) {
					args := append([]string{"release", "check"}, selected...)
					if strict {
						args = append(args, "--strict")
					}
					r := j.json(exit, effects{}, args...)
					if len(r.Release.Features) != map[bool]int{true: 1, false: 3}[scope != ""] {
						t.Fatal(r)
					}
					for _, f := range r.Release.Features {
						state := "pending"
						if mode == "chain" && f.Feature != "gamma" {
							state = "superseded"
						}
						if len(f.Evidence) != 2 || f.Evidence[0].State != state || f.Evidence[1].State != state {
							t.Fatal(f)
						}
					}
					if strict && r.Release.Worktree.InputBinding != "matched" {
						t.Fatal(r)
					}
				}
				compare("release"+scope, "rev-parse, status, ls-tree, status, rev-parse", func() { release(false) })
				compare("verify"+scope, "rev-parse, status, ls-tree", func() {
					args := append([]string{"verify"}, selected...)
					r := j.json(0, effects{probe: true}, append(args, "--check")...)
					if len(r.Evidence) != 0 {
						t.Fatal(r)
					}
					if scope == "" {
						requireOutcomes(t, r, "alpha=nothing-to-verify", "beta=nothing-to-verify", "gamma=nothing-to-verify")
					}
				})
				compare("adopt"+scope, "status, ls-tree", func() {
					r := j.json(0, effects{}, append([]string{"adopt"}, selected...)...)
					if r.Adoption.Workload.AssessedTasks != 0 {
						t.Fatal(r)
					}
				})
				if scope != "" {
					calls := j.gitCalls(func() { release(true) })
					want := []string{"rev-parse\t--verify\tHEAD^{commit}", "status\t--porcelain\t--untracked-files=all\t-z\t--\t.\t:(exclude).walden", "ls-tree\t-r\tOID", "status\t--porcelain\t-z", "ls-tree\t-r\t-z\tOID\t--\t.walden/specs"}
					paths := []string{"specs/alpha/requirements.md", "specs/alpha/design.md", "specs/alpha/tasks.md", "evidence/alpha.json"}
					if mode != "free" {
						paths = append(paths, "specs/beta/requirements.md", "specs/gamma/requirements.md")
					}
					for _, p := range paths {
						want = append(want, "ls-tree\t-z\tOID\t--\t.walden/"+p)
						if !strings.HasSuffix(p, ".json") {
							want = append(want, "cat-file\tblob\tOID")
						}
					}
					want = append(want, want[0])
					if !slices.Equal(calls, want) {
						t.Errorf("strict got %q want %q", calls, want)
					}
				}
			}
			j.root = copyRepo(t, j.root)
			j.add("control", "", ownerLeaf{ids: "1", done: true})
			j.commit()
			compare("apply", "status, ls-tree, rev-parse, status, ls-tree, status, ls-tree", func() {
				r := j.json(0, effects{proofs: "control-1", writes: ledgerRel("control"), probe: true}, "adopt", "--apply")
				if !slices.Equal(r.Adoption.Features[2].Verified, []string{"1.1"}) {
					t.Fatal(r.Adoption)
				}
			})
		})
	}
}
