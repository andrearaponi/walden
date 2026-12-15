package app

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
)

func ownerRoot(t *testing.T) string {
	for _, cmd := range []string{"git", "sh"} {
		if _, err := exec.LookPath(cmd); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	t.Chdir(root)
	return root
}

func ownerValue[T any](t *testing.T, field string, value any) T {
	t.Helper()
	v, ok := value.(T)
	if !ok {
		t.Fatalf("%s: got %T, want %T", field, value, v)
	}
	return v
}

func ownerWire(t *testing.T, raw string, exit int) map[string]any {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal([]byte(raw), &env); err != nil || env["schema_version"] != "v0beta1" || env["ok"] != (exit == 0) {
		t.Fatalf("bad envelope %s: %v", raw, err)
	}
	r := ownerValue[map[string]any](t, "result", env["result"])
	if r["exit_code"] != float64(exit) {
		t.Fatal(r)
	}
	return r
}

func ownerRead(t *testing.T, args ...string) string {
	t.Helper()
	out, err, code := runCommand(t, args)
	again, stderr, status := runCommand(t, args)
	if code != 0 || status != 0 || err != "" || stderr != "" || out == "" || out != again {
		t.Fatalf("%v unstable or failed: %d %s %s %s", args, code, err, stderr, out)
	}
	return out
}

func impactRow(op, target string, ids ...string) string {
	var refs []string
	for _, id := range ids {
		refs = append(refs, "`"+target+"#"+id+"`")
	}
	return "| " + op + " | " + strings.Join(refs, ", ") + " | Transfer. |\n"
}

func impact(rows string) string {
	return "\n### Impact On Existing Contracts\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" + rows + "\n"
}

func TestSupersessionIntegrityReports(t *testing.T) {
	const ac1, ac2, ac3 = "R1.AC1", "R1.AC2", "R1.AC3"
	const body = "## Requirements\n\n### R1 Rules\n\n1. `R1.AC1` The system SHALL serve.\n"
	set := func(root, name, rows, extra string) {
		writeRequirementsDocument(t, root, name, "approved", "# Requirements Document\n\n## Introduction\n"+impact(rows)+body+extra)
	}
	t.Run("holes", func(t *testing.T) {
		root := ownerRoot(t)
		set(root, "alpha", impactRow("Replace", "beta", ac1), "2. `R1.AC2` The system SHALL log.\n3. `R1.AC3` The system SHALL wait.\n")
		set(root, "beta", impactRow("Replace", "alpha", ac1, ac2, ac3)+impactRow("Retire", "alpha", "R1"), "")
		doc := spec.Document{Path: filepath.Join(root, ".walden/specs/alpha/tasks.md"), Fields: map[string]string{"status": "draft", "last_modified": "2026-10-04T06:00:00Z"}, Body: "# Implementation Plan\n\n- [ ] 1. Execute\n  - Requirements: `R1.AC2`, `R1.AC3`\n  - Design: Architecture\n  - Verification:\n    - command: [\"sh\", \"-c\", \"true\"]\n      covers: [\"R1.AC3\"]\n"}
		if err := spec.SaveDocument(doc); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			op                      string
			ids                     []string
			holes, kind, tag, state string
		}{
			{"", nil, "unnamed:R1.AC1 uncovered:R1.AC2 not-standing:R1.AC3", "", "", "pending"},
			{"Qualify", []string{ac3}, "unnamed:R1.AC1 uncovered:R1.AC2 not-standing:R1.AC3", "qualifies", "qualified", "pending"},
			{"Replace", []string{ac2}, "unnamed:R1.AC1 not-standing:R1.AC3", "supersedes", "superseded", "pending"},
			{"Replace", []string{ac1, ac2, ac3}, "", "supersedes", "superseded", "superseded"},
		} {
			if tc.op != "" {
				set(root, "delta", impactRow(tc.op, "alpha", tc.ids...), "")
			}
			plain := ownerRead(t, "trace", "alpha")
			md := ownerRead(t, "trace", "alpha", "--markdown")
			result := ownerWire(t, ownerRead(t, "trace", "alpha", "--json"), 0)
			tr := ownerValue[map[string]any](t, "trace", result["trace"])
			var holes []string
			for _, item := range ownerValue[[]any](t, "holes", tr["holes"]) {
				h := ownerValue[map[string]any](t, "hole", item)
				holes = append(holes, fmt.Sprint(h["kind"], ":", h["statement"]))
			}
			if strings.Join(holes, " ") != tc.holes || !strings.Contains(plain, fmt.Sprintf("%d hole(s)", len(holes))) || !(len(holes) == 0 && strings.Contains(md, "Holes: none") || strings.Contains(md, fmt.Sprintf("Holes: %d", len(holes)))) {
				t.Fatalf("want %s got %v\n%s\n%s", tc.holes, tr, plain, md)
			}
			for _, line := range strings.Split(md, "\n") {
				if strings.HasPrefix(line, "|") && strings.Count(line, "|") != 6 {
					t.Fatal(line)
				}
			}
			stmts := ownerValue[[]any](t, "statements", tr["statements"])
			leaves := ownerValue[[]any](t, "leaves", tr["leaves"])
			if len(stmts) != 3 || len(leaves) != 1 || ownerValue[map[string]any](t, "leaf", leaves[0])["state"] != tc.state {
				t.Fatal(tr)
			}
			for i, id := range []string{ac1, ac2, ac3} {
				s := ownerValue[map[string]any](t, "statement", stmts[i])
				var want any
				for _, linked := range tc.ids {
					if linked == id {
						want = []any{map[string]any{"kind": tc.kind, "by": "delta"}}
					}
				}
				textID, mdID := id, "`"+id+"`"
				if want != nil {
					textID += " [" + tc.tag + " by delta]"
					mdID += " (" + tc.tag + " by `delta`)"
				}
				if s["id"] != id || !reflect.DeepEqual(s["links"], want) || !strings.Contains(plain, textID+": named by") || !strings.Contains(md, "| "+mdID+" |") || !strings.Contains(plain, tc.state) || !strings.Contains(md, tc.state) {
					t.Fatalf("%v %s %s", tr, plain, md)
				}
			}
		}
	})
	for _, mode := range []string{"pair", "retire", "long", "heading", "mixed", "supported"} {
		t.Run(mode, func(t *testing.T) {
			root := ownerRoot(t)
			op, kind := "Replace", "supersedes"
			if mode == "retire" {
				op, kind = "Retire", "retires"
			}
			extra := ""
			if mode == "supported" {
				extra = "2. `R1.AC2` The system SHALL log.\n"
			}
			set(root, "alpha", impactRow(op, "beta", ac1), extra)
			target := "alpha"
			if mode == "long" {
				target = "gamma"
				set(root, "gamma", impactRow(op, "alpha", ac1)+impactRow(op, "zeta", ac1), "")
				set(root, "zeta", "", "")
			}
			rows := impactRow(op, target, ac1)
			if mode == "heading" {
				rows += impactRow(op, target, "R1")
			}
			if mode == "mixed" {
				set(root, "other", "", "")
				rows += impactRow("Qualify", "alpha", ac1) + impactRow("Qualify", "alpha", ac1)
			}
			check := func(tracked bool) {
				plain := ownerRead(t, "consolidate")
				result := ownerWire(t, ownerRead(t, "consolidate", "--json"), 0)
				cons := ownerValue[map[string]any](t, "consolidation", result["consolidation"])
				refused := map[string]string{"alpha#" + ac1: "beta", "beta#" + ac1: "alpha"}
				if mode == "long" {
					refused["gamma#"+ac1] = "beta"
					refused["alpha#"+ac1] = "gamma"
					refused["zeta#"+ac1] = "gamma"
				}
				if mode == "supported" {
					clear(refused)
				}
				if mode == "pair" || mode == "supported" {
					if !strings.Contains(plain, "reciprocal supersedes conflict") {
						t.Fatal(plain)
					}
				}
				for _, item := range ownerValue[[]any](t, "findings", cons["findings"]) {
					f := ownerValue[map[string]any](t, "finding", item)
					msg := ownerValue[string](t, "message", f["message"])
					if !strings.Contains(msg, "no independent owner") {
						continue
					}
					id := ownerValue[string](t, "subject", f["subject"])
					source := refused[id]
					if source == "" || f["kind"] != "statement-link" || f["feature"] != source || !strings.Contains(msg, kind) || !strings.Contains(msg, id) || !strings.Contains(msg, source) || !strings.Contains(plain, msg) {
						t.Fatalf("unexpected refusal %v %s", f, plain)
					}
					delete(refused, id)
				}
				if len(refused) != 0 {
					t.Fatalf("missing %v: %s", refused, plain)
				}
				if !tracked || mode == "supported" {
					return
				}
				link := func(kind, by, name, id string) any {
					return map[string]any{"kind": kind, "source": by, "target_feature": name, "target_id": id}
				}
				var want any
				switch mode {
				case "heading":
					want = []any{link(kind, "beta", "alpha", "R1")}
				case "mixed":
					want = []any{link("qualifies", "beta", "alpha", ac1), link("retires", "delta", "other", ac1)}
					for _, tag := range []string{"[qualified by beta]", "[retired by delta]"} {
						if strings.Count(plain, tag) != 1 {
							t.Fatal(plain)
						}
					}
				}
				_, present := cons["statement_links"]
				if present != (want != nil) || !reflect.DeepEqual(cons["statement_links"], want) || strings.Contains(plain, "Statement links:") != present || strings.Contains(plain, "[superseded by beta]") {
					t.Fatalf("links %v want %v\n%s", cons["statement_links"], want, plain)
				}
			}
			untracked := root
			root = ownerRoot(t)
			set(root, "alpha", impactRow(op, "beta", ac1), extra)
			if mode == "long" {
				set(root, "gamma", impactRow(op, "alpha", ac1)+impactRow(op, "zeta", ac1), "")
				set(root, "zeta", "", "")
			}
			set(root, "beta", rows, extra)
			check(false)
			root = untracked
			t.Chdir(root)
			if _, code := consolidationJSON(t, "consolidate", "start"); code != 0 {
				t.Fatal("start")
			}
			set(root, "beta", rows, extra+"\nPending change.\n")
			if mode == "mixed" {
				set(root, "delta", impactRow("Retire", "other", ac1), "")
			}
			check(true)
		})
	}
}
