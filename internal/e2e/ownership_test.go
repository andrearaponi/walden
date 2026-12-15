package e2e

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/spec"
)

func ownerCLI(t *testing.T) string {
	for _, tool := range []string{"go", "git", "sh", "wc", "tr", "grep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return diagnosticsNativeCLI(t)
}

type journey struct {
	t                       *testing.T
	binary, root, out, runs string
}

func ownerFixture(t *testing.T, binary string) journey {
	j := journey{t, binary, t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "probe")}
	gitIn(t, j.root, "init", "-q", "-b", "main")
	gitIn(t, j.root, "config", "user.name", "Test")
	gitIn(t, j.root, "config", "user.email", "test@example.com")
	diagnosticsNativeJSON(t, binary, j.root, 0, "repo", "init")
	writeFile(t, j.root, "src.txt", "first\n")
	probeDeclaration(t, j.root, j.runs)
	j.commit()
	return j
}
func (j journey) commit() {
	gitIn(j.t, j.root, "add", "-A")
	gitIn(j.t, j.root, "commit", "-qm", "fixture")
	data, err := exec.Command("git", "-C", j.root, "status", "--porcelain").CombinedOutput()
	if err != nil || len(data) != 0 {
		j.t.Fatal(string(data), err)
	}
}
func transfer(op, target string, ids ...string) string {
	if len(ids) == 0 {
		ids = []string{"1", "2"}
	}
	var refs []string
	for _, id := range ids {
		refs = append(refs, "`"+target+"#R1.AC"+id+"`")
	}
	return "| " + op + " | " + strings.Join(refs, ", ") + " | Transfer. |\n"
}

type ownerLeaf struct {
	ids                    string
	done, delivery, source bool
}

func (j journey) add(name, links string, leaves ...ownerLeaf) {
	t := j.t
	t.Helper()
	if len(leaves) == 0 {
		leaves = []ownerLeaf{{ids: "1"}, {ids: "2"}}
	}
	diagnosticsNativeJSON(t, j.binary, j.root, 0, "feature", "init", name)
	f, err := spec.LoadFeature(j.root, name)
	if err != nil {
		t.Fatal(err)
	}
	f.Requirements.Body = "# Requirements Document\n\n## Introduction\n\nA record.\n"
	if links != "" {
		f.Requirements.Body += "\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" + links
	}
	f.Requirements.Body += "\n## Requirements\n\n### R1 Records\n\n**User Story:** As a reader, I want records, so that I can check results.\n\n#### Acceptance Criteria\n\n"
	f.Design.Body = "# Feature Design\n\n## Architecture\n\nOne file.\n\n## Options Considered\n\nOne per leaf or one shared log.\n\n## Simplicity And Elegance Review\n\nOne log.\n\n## Failure Modes And Tradeoffs\n\nA failed write loses the marker.\n\n## Verification Plan\n\nCheck the markers.\n\n## Requirement Coverage\n\n| Requirement | Covered By |\n| --- | --- |\n| `R1` | markers |\n"
	parent := "x"
	for _, l := range leaves {
		if !l.done {
			parent = " "
		}
	}
	f.Tasks.Body = "# Implementation Plan\n\n- [" + parent + "] 1. Record markers\n"
	seen := map[string]bool{}
	for i, l := range leaves {
		id := fmt.Sprint(i + 1)
		step := lineStep(j.out, name+"-"+id)
		if l.source {
			step[2] += "; grep -q first src.txt"
		}
		argv, err := json.Marshal(step)
		if err != nil {
			t.Fatal(err)
		}
		var refs, covers []string
		for _, n := range strings.Fields(l.ids) {
			ac := "R1.AC" + n
			if !seen[ac] {
				f.Requirements.Body += n + ". `" + ac + "` WHEN called, the system SHALL record marker " + n + ".\n   - Acceptance check: marker " + n + " exists.\n"
				seen[ac] = true
			}
			refs = append(refs, "`"+ac+"`")
			covers = append(covers, "\""+ac+"\"")
		}
		box := " "
		if l.done {
			box = "x"
		}
		f.Tasks.Body += "  - [" + box + "] 1." + id + " Record marker\n    - Requirements: " + strings.Join(refs, ", ") + "\n    - Design: Architecture\n"
		if l.delivery {
			f.Tasks.Body += "    - Proof: delivery\n"
		}
		f.Tasks.Body += "    - Verification:\n      - command: " + string(argv) + "\n        covers: [" + strings.Join(covers, ", ") + "]\n"
	}
	for _, doc := range []spec.Document{f.Requirements, f.Design, f.Tasks} {
		if err := spec.SaveDocument(doc); err != nil {
			t.Fatal(err)
		}
	}
	for _, phase := range []string{"requirements", "design", "tasks"} {
		for _, verb := range []string{"open", "approve"} {
			diagnosticsNativeJSON(t, j.binary, j.root, 0, "review", verb, name, "--phase", phase)
		}
	}
}

// Compare all regular fixture files, including the absence of optional ledgers.
func (j journey) files() map[string]string {
	files := waldenBytes(j.t, j.root)
	err := filepath.WalkDir(j.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".walden" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(path)
		files[path] = string(b)
		return err
	})
	if err != nil {
		j.t.Fatal(err)
	}
	return files
}

type effects struct {
	proofs, writes string
	probe          bool
}

func (j journey) observe(want effects, run func()) {
	j.t.Helper()
	before := j.files()
	lines, probes := len(logLines(j.t, j.out)), countLines(j.t, j.runs)
	run()
	after := j.files()
	for _, rel := range strings.Fields(want.writes) {
		path := filepath.Join(j.root, ".walden", rel)
		if after[path] == "" || before[path] == after[path] {
			j.t.Fatalf("no write to %s", rel)
		}
		delete(before, path)
		delete(after, path)
	}
	if !maps.Equal(before, after) {
		j.t.Fatal("unexpected fixture write")
	}
	if got := logLines(j.t, j.out)[lines:]; !slices.Equal(got, strings.Fields(want.proofs)) {
		j.t.Fatalf("proofs %v want %s", got, want.proofs)
	}
	if countLines(j.t, j.runs)-probes != map[bool]int{true: 1}[want.probe] {
		j.t.Fatalf("unexpected probe count, expected probe=%t", want.probe)
	}
}
func (j journey) json(exit int, want effects, args ...string) output.Result {
	j.t.Helper()
	var r output.Result
	j.observe(want, func() { r = diagnosticsNativeJSON(j.t, j.binary, j.root, exit, args...) })
	return r
}
func (j journey) text(exit int, want effects, args ...string) string {
	j.t.Helper()
	var result string
	j.observe(want, func() {
		out, stderr, status := diagnosticsNativeRun(j.t, j.binary, j.root, args...)
		if status != exit || exit == 0 && stderr != "" || exit != 0 && out != "" || out+stderr == "" {
			j.t.Fatalf("%v exit %d: %s %s", args, status, out, stderr)
		}
		result = out + stderr
	})
	return result
}
func ledgerRel(name string) string { return "evidence/" + name + ".json" }
