package workflow

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
)

// writeChainFixture is a feature with two leaf tasks: the proof of the first
// has two steps, the proof of the second has one.
func writeChainFixture(t *testing.T, root string) {
	t.Helper()
	writeFreshFeatureDoc(t, root, "todo-app-demo", "requirements.md", `---
status: approved
approved_at: 2026-03-21T14:00:00Z
last_modified: 2026-03-21T14:00:00Z
---

# Requirements Document
`)
	writeFreshFeatureDoc(t, root, "todo-app-demo", "design.md", `---
status: approved
approved_at: 2026-03-21T14:10:00Z
last_modified: 2026-03-21T14:10:00Z
source_requirements_approved_at: 2026-03-21T14:00:00Z
---

# Feature Design
`)
	writeFreshFeatureDoc(t, root, "todo-app-demo", "tasks.md", `---
status: approved
approved_at: 2026-03-21T14:20:00Z
last_modified: 2026-03-21T14:20:00Z
source_design_approved_at: 2026-03-21T14:10:00Z
---

# Implementation Plan

- [ ] 1. Build parser
  - [ ] 1.1 Implement parser
    - Requirements: `+"`R1`"+`
    - Design: Task Store
    - Verification:
      - command: ["go", "vet", "./internal/spec"]
      - command: ["go", "test", "./internal/spec"]
  - [ ] 1.2 Implement readiness
    - Requirements: `+"`R1`"+`
    - Design: Execution Service
    - Verification:
      - command: ["go", "test", "./internal/workflow"]
`)
}

// chainHanded reads, in the context a runner double received, the chain the
// command it stands for would find in its environment. The variable is the
// only entry a proof or a probe adds.
func chainHanded(t *testing.T, ctx context.Context) proofchain.Chain {
	t.Helper()
	entries := shell.EnvFrom(ctx)
	if len(entries) != 1 {
		t.Errorf("the command was handed %d environment entries, want the chain alone: %v", len(entries), entries)
		return nil
	}
	value, found := strings.CutPrefix(entries[0], proofchain.EnvVar+"=")
	if !found {
		t.Errorf("the command was handed %q, want %s", entries[0], proofchain.EnvVar)
		return nil
	}
	chain, err := proofchain.Parse(value)
	if err != nil {
		t.Errorf("the command was handed a value that is not a chain: %v", err)
	}
	return chain
}

// chainContexts are the two starts of a command: outside any chain, and
// inside the proof of a task of another root.
func chainContexts() []struct {
	name  string
	ctx   context.Context
	above proofchain.Chain
} {
	above := proofchain.Chain{{Root: "/elsewhere", Feature: "other", Task: "3"}}
	return []struct {
		name  string
		ctx   context.Context
		above proofchain.Chain
	}{
		{"outside a chain", context.Background(), nil},
		{"under the proof of another root", proofchain.NewContext(context.Background(), above), above},
	}
}

// under is the chain a command is handed: what runs above, then its own entry.
func under(above proofchain.Chain, entry proofchain.Entry) proofchain.Chain {
	return append(append(proofchain.Chain{}, above...), entry)
}

func TestProofStepsReceiveTheChain(t *testing.T) {
	for _, tc := range chainContexts() {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeChainFixture(t, root)
			overrideIdentityRunner(t, identityYielding("100644 blob aaa\tmain.go\n"))
			overrideProbeRunner(t, probeFunc(func(context.Context, string, ...string) (shell.Response, error) {
				return shell.Response{ExitCode: 0}, nil
			}))
			spelled := proofchain.Root(root)
			task := func(id string) proofchain.Chain {
				return under(tc.above, proofchain.Entry{Root: spelled, Feature: "todo-app-demo", Task: id})
			}

			var handed []proofchain.Chain
			runner := runnerFunc(func(ctx context.Context, name string, args ...string) (shell.Response, error) {
				handed = append(handed, chainHanded(t, ctx))
				return shell.Response{Stdout: "ok", ExitCode: 0}, nil
			})
			expect := func(command string, want ...proofchain.Chain) {
				t.Helper()
				if !reflect.DeepEqual(handed, want) {
					t.Errorf("%s handed its steps\n  %v\nwant\n  %v", command, handed, want)
				}
				handed = nil
			}

			if _, err := CompleteTask(tc.ctx, root, "todo-app-demo", "1.1", runner); err != nil {
				t.Fatalf("CompleteTask: %v", err)
			}
			expect("CompleteTask", task("1.1"), task("1.1"))

			if _, err := CompleteAllTasks(tc.ctx, root, "todo-app-demo", runner); err != nil {
				t.Fatalf("CompleteAllTasks: %v", err)
			}
			expect("CompleteAllTasks", task("1.2"))

			if _, err := Verify(tc.ctx, root, "todo-app-demo", true, false, runner); err != nil {
				t.Fatalf("Verify: %v", err)
			}
			expect("Verify", task("1.1"), task("1.1"), task("1.2"))

			if _, err := VerifyTask(tc.ctx, root, "todo-app-demo", "1.2", true, runner); err != nil {
				t.Fatalf("VerifyTask: %v", err)
			}
			expect("VerifyTask", task("1.2"))
		})
	}
}

func TestProbesReceiveTheChain(t *testing.T) {
	for _, tc := range chainContexts() {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeChainFixture(t, root)
			writeProbes(t, root, "- go: [\"go\", \"version\"]\n- git: [\"git\", \"--version\"]\n")
			overrideIdentityRunner(t, identityYielding("100644 blob aaa\tmain.go\n"))
			spelled := proofchain.Root(root)
			probe := func(name string) proofchain.Chain {
				return under(tc.above, proofchain.Entry{Root: spelled, Probe: name})
			}

			var handed []proofchain.Chain
			overrideProbeRunner(t, probeFunc(func(ctx context.Context, name string, args ...string) (shell.Response, error) {
				handed = append(handed, chainHanded(t, ctx))
				return shell.Response{Stdout: name + " 1.0", ExitCode: 0}, nil
			}))
			steps := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
				return shell.Response{Stdout: "ok", ExitCode: 0}, nil
			})
			// A process captures the profile of a root once: each command
			// below stands for a process of its own.
			expect := func(command string) {
				t.Helper()
				if want := []proofchain.Chain{probe("go"), probe("git")}; !reflect.DeepEqual(handed, want) {
					t.Errorf("%s handed its probes\n  %v\nwant\n  %v", command, handed, want)
				}
				handed = nil
				resetProfileCaptureForTests()
			}

			if _, err := CompleteTask(tc.ctx, root, "todo-app-demo", "1.1", steps); err != nil {
				t.Fatalf("CompleteTask: %v", err)
			}
			expect("CompleteTask")

			if _, err := Verify(tc.ctx, root, "todo-app-demo", true, false, steps); err != nil {
				t.Fatalf("Verify: %v", err)
			}
			expect("Verify")

			if _, err := ReadEvidence(tc.ctx, root, "todo-app-demo"); err != nil {
				t.Fatalf("ReadEvidence: %v", err)
			}
			expect("ReadEvidence")
		})
	}
}
