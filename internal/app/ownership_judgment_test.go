package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSupersessionIntegrityJudgment(t *testing.T) {
	root := ownerRoot(t)
	gitInApp(t, root, "init", "-b", "main")
	gitInApp(t, root, "config", "user.name", "Test")
	gitInApp(t, root, "config", "user.email", "test@example.com")
	const a, b = "R1.AC1", "R1.AC2"
	leaf := func(id int, req, covers string) string {
		return fmt.Sprintf("- [ ] %d. Work\n  - Requirements: %s\n  - Design: Architecture\n  - Verification:\n    - command: [\"sh\", \"-c\", \"true\"]\n      covers: [%s]\n", id, req, covers)
	}
	plan := leaf(1, "`R1.AC1`", "\"R1.AC1\"") + leaf(2, "`R1.AC2`", "\"R1.AC2\"")
	add := func(name, rows, tasks string) {
		req := "# Requirements Document\n\n## Introduction\n\nEvaluation.\n" + impact(rows) + "## Requirements\n\n### R1 Rules\n\n1. `R1.AC1` WHEN called, the system SHALL run.\n   - Acceptance check: run.\n2. `R1.AC2` WHEN called, the system SHALL log.\n   - Acceptance check: logged.\n\n## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC2`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
		writeApprovedPlan(t, root, name, req, "# Implementation Plan\n\n"+tasks)
	}
	add("alpha", impactRow("Replace", "beta", a, b)+impactRow("Replace", "gamma", a, b), plan+leaf(3, "`R1.AC1`", "\"R1.AC1\""))
	for _, name := range []string{"gamma", "beta"} {
		add(name, impactRow("Replace", "alpha", a, b), plan)
	}
	add("other", impactRow("Replace", "peer", b), plan+leaf(3, "`R1.AC1`", "\"C1\"")+leaf(4, "`R1.AC1`", "\"R1.AC2\"")+leaf(5, "`R1.AC2`", "\"R1.AC1\"")+leaf(6, "`R1`", ""))
	add("peer", impactRow("Replace", "other", a, "R1"), plan)
	add("retirer", impactRow("Retire", "other", "C1"), plan)
	commit := func() { gitInApp(t, root, "add", "-A"); gitInApp(t, root, "commit", "-m", "fixture") }
	commit()
	check := func(name string, exit int, warnings []any, want ...string) {
		t.Helper()
		args := []string{"release", "check", name}
		plain, err, c := runCommand(t, args)
		if c != exit || exit == 0 && err != "" || exit != 0 && plain != "" {
			t.Fatalf("%d %s %s", c, plain, err)
		}
		raw, stderr, status := runCommand(t, append(args, "--json"))
		if status != exit || stderr != "" {
			t.Fatalf("%d %s %s", status, raw, stderr)
		}
		r := ownerWire(t, raw, exit)
		if fmt.Sprint(r["warnings"]) != fmt.Sprint(warnings) && !(warnings == nil && r["warnings"] == nil) {
			t.Fatalf("warnings %v want %v\n%s", r["warnings"], warnings, plain+err)
		}
		for _, w := range warnings {
			if strings.Count(plain+err, w.(string)) != 1 {
				t.Fatal(plain + err)
			}
		}
		f := r["release"].(map[string]any)["features"].([]any)[0].(map[string]any)
		ev := f["evidence"].([]any)
		if len(ev) != len(want) {
			t.Fatal(f)
		}
		for i, item := range ev {
			row := item.(map[string]any)
			parts := strings.Fields(want[i])
			var credits any
			if len(parts) > 1 {
				var links []any
				for _, pair := range parts[1:] {
					by, kind, _ := strings.Cut(pair, ":")
					links = append(links, map[string]any{"kind": kind, "by": by})
				}
				credits = links
			}
			if row["task_id"] != fmt.Sprint(i+1) || row["state"] != parts[0] || !reflect.DeepEqual(row["superseded_by"], credits) {
				t.Fatalf("got %v want %v", row, want[i])
			}
		}
	}
	warnings := []any{"alpha#R1.AC1: no independent owner (beta, gamma); review declarations or satisfy ordinary proofs", "alpha#R1.AC2: no independent owner (beta, gamma); review declarations or satisfy ordinary proofs"}
	check("alpha", 1, warnings, "pending", "pending", "pending")
	check("other", 1, nil, "superseded peer:supersedes", "pending", "superseded peer:supersedes retirer:retires", "pending", "pending", "pending")
	check("peer", 1, nil, "pending", "superseded other:supersedes")
	if out, err, c := runCommand(t, []string{"task", "complete-all", "alpha"}); c != 0 {
		t.Fatal(out, err)
	}
	commit()
	check("alpha", 0, warnings, "verified", "verified", "verified")
	add("delta", impactRow("Supersede", "alpha", a, b), plan)
	commit()
	check("alpha", 0, nil, "superseded delta:supersedes", "superseded delta:supersedes", "superseded delta:supersedes")
}
