package proofchain

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// proofEntry and probeEntry are entries as they travel in the variable. The
// tests write the value key by key, so that no table leans on Encode.
func proofEntry(root, feature, task string) map[string]string {
	return map[string]string{"root": root, "feature": feature, "task": task}
}

func probeEntry(root, name string) map[string]string {
	return map[string]string{"root": root, "probe": name}
}

func chainValue(t *testing.T, entries ...map[string]string) string {
	t.Helper()
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParse(t *testing.T) {
	t.Run("no chain", func(t *testing.T) {
		for _, value := range []string{"", " ", "\n\t", "null", "[]"} {
			chain, err := Parse(value)
			if err != nil || len(chain) != 0 {
				t.Errorf("Parse(%q) = %v, %v; want no chain and no error", value, chain, err)
			}
		}
	})

	t.Run("a chain, outermost first", func(t *testing.T) {
		got, err := Parse(`[{"root":"/repo","feature":"todo-app","task":"1.2"},{"root":"/other","probe":"go"}]`)
		want := Chain{
			{Root: "/repo", Feature: "todo-app", Task: "1.2"},
			{Root: "/other", Probe: "go"},
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Parse = %#v, %v; want %#v", got, err, want)
		}
	})

	t.Run("a key it does not know is passed over", func(t *testing.T) {
		got, err := Parse(`[{"root":"/repo","feature":"todo-app","task":"2","since":"later"}]`)
		want := Chain{{Root: "/repo", Feature: "todo-app", Task: "2"}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Parse = %#v, %v; want %#v", got, err, want)
		}
	})

	t.Run("not a chain", func(t *testing.T) {
		const noList = "it is not a JSON list of entries"
		const neither = "names neither a probe nor a feature with a task"
		for _, tc := range []struct{ value, reason string }{
			{"not a chain", noList},
			{`{"root":"/repo","feature":"todo-app","task":"2"}`, noList},
			{`[1]`, noList},
			{`[{"root":"/repo","feature":"todo-app","task":"2"}`, noList},
			{`[null]`, "entry 1 names no root"},
			{`[{"feature":"todo-app","task":"2"}]`, "entry 1 names no root"},
			{`[{"root":"/repo","feature":"todo-app","task":"2"},{"root":"/repo","probe":"go","task":"2"}]`, "entry 2 names both a probe and a task"},
			{`[{"root":"/repo","probe":"go","feature":"todo-app"}]`, "entry 1 names both a probe and a task"},
			{`[{"root":"/repo"}]`, "entry 1 " + neither},
			{`[{"root":"/repo","feature":"todo-app"}]`, "entry 1 " + neither},
			{`[{"root":"/repo","probe":"go"},{"root":"/repo","task":"2"}]`, "entry 2 " + neither},
		} {
			chain, err := Parse(tc.value)
			if err == nil || err.Error() != tc.reason || chain != nil {
				t.Errorf("Parse(%q) = %v, %v; want the error %q", tc.value, chain, err, tc.reason)
			}
		}
	})
}

func TestEnter(t *testing.T) {
	// Two roots that exist and hold nothing: no plan, no ledger, no task that
	// is completed or verified. The answer of Enter is the same for each.
	repo := Root(t.TempDir())
	elsewhere := Root(t.TempDir())

	oneTask := Target{Root: repo, Feature: "todo-app", Task: "2", Proofs: true}
	everyTask := Target{Root: repo, Feature: "todo-app", Proofs: true}
	everyFeature := Target{Root: repo, Proofs: true}
	probesOnly := Target{Root: repo, Feature: "todo-app"}

	const refused = ": refused, nothing was run. "
	const above = "Running above this command, outermost first: "
	taskAbove := "task 2 of todo-app in " + repo
	taskRefusal := "task 2 of todo-app is running its proof above this command, which would run that proof again" + refused +
		above + taskAbove + ". In the plan, remove the step or narrow it to walden verify todo-app --task <another task>"
	cycleRefusal := "task 2 of todo-app is running its proof above this command, which would run that proof again" + refused +
		above + taskAbove + " > task 1 of billing in " + repo + ". In the plan, remove the step or narrow it to walden verify todo-app --task <another task>"
	probeRefusal := `environment probe "go" of this repository started this command, which would run the probe again` + refused +
		above + "probe go in " + repo + ". Remove the Walden command from the probe in .walden/environment.md"
	unreadable := func(reason, shown string) string {
		return "WALDEN_PROOF_CHAIN does not hold a chain of proofs (" + reason + ")" + refused +
			"Its value: " + strconv.Quote(shown) + ". Walden sets the variable for the steps it starts; unset it to run this command on its own"
	}

	// others is a chain of proofs that the targets above do not address.
	others := func(n int) []map[string]string {
		var entries []map[string]string
		for i := 1; i <= n; i++ {
			entries = append(entries, proofEntry(elsewhere, "other", strconv.Itoa(i)))
		}
		return entries
	}
	var eightNames []string
	for i := 1; i <= 8; i++ {
		eightNames = append(eightNames, "task "+strconv.Itoa(i)+" of other in "+elsewhere)
	}
	limitRefusal := "8 proofs and probes are running above this command, the most Walden nests" + refused +
		above + strings.Join(eightNames, " > ")
	eightWithTheTask := append(others(7), proofEntry(repo, "todo-app", "2"))

	long := strings.Repeat("x", 300)

	cases := []struct {
		name   string
		value  string
		target Target
		want   string // the whole error, or empty when the command runs
	}{
		// task complete <feature> <id>, verify <feature> --task <id>
		{"one task, under its own proof", chainValue(t, proofEntry(repo, "todo-app", "2")), oneTask, taskRefusal},
		{"one task, under another task of its feature", chainValue(t, proofEntry(repo, "todo-app", "1")), oneTask, ""},
		{"one task, under a task with its id in another feature", chainValue(t, proofEntry(repo, "billing", "2")), oneTask, ""},
		{"one task, under a probe of the root", chainValue(t, probeEntry(repo, "go")), oneTask, probeRefusal},

		// verify <feature>, task complete-all <feature>, adopt <feature> --apply
		{"every task of a feature, under one of them", chainValue(t, proofEntry(repo, "todo-app", "2")), everyTask, taskRefusal},
		{"every task of a feature, under a task of another feature", chainValue(t, proofEntry(repo, "billing", "2")), everyTask, ""},
		{"every task of a feature, under a probe of the root", chainValue(t, probeEntry(repo, "go")), everyTask, probeRefusal},

		// adopt --apply
		{"every feature of the root, under a proof of the root", chainValue(t, proofEntry(repo, "todo-app", "2")), everyFeature, taskRefusal},
		{"every feature of the root, under a probe of the root", chainValue(t, probeEntry(repo, "go")), everyFeature, probeRefusal},
		{"every feature of the root, under a proof of another root", chainValue(t, proofEntry(elsewhere, "todo-app", "2")), everyFeature, ""},

		// evidence status <feature>
		{"probes only, under a proof of the feature", chainValue(t, proofEntry(repo, "todo-app", "2")), probesOnly, ""},
		{"probes only, under a probe of the root", chainValue(t, probeEntry(repo, "go")), probesOnly, probeRefusal},
		{"probes only, under a probe of another root", chainValue(t, probeEntry(elsewhere, "go")), probesOnly, ""},

		// The same names in another root are another proof and another probe.
		{"one task, under its names in another root", chainValue(t, proofEntry(elsewhere, "todo-app", "2")), oneTask, ""},
		{"every task of a feature, under a probe of another root", chainValue(t, probeEntry(elsewhere, "go")), everyTask, ""},

		// A proof of todo-app verifies billing, whose proof verifies todo-app.
		{"the third command of a cycle through two features", chainValue(t, proofEntry(repo, "todo-app", "2"), proofEntry(repo, "billing", "1")), everyTask, cycleRefusal},
		{"the second command of that cycle", chainValue(t, proofEntry(repo, "todo-app", "2")), Target{Root: repo, Feature: "billing", Proofs: true}, ""},

		// The limit.
		{"seven entries", chainValue(t, others(7)...), everyTask, ""},
		{"eight entries", chainValue(t, others(8)...), everyTask, limitRefusal},
		{"eight entries, for a command that runs probes only", chainValue(t, others(8)...), probesOnly, limitRefusal},
		{"eight entries that hold the task: the limit comes first", chainValue(t, eightWithTheTask...), oneTask,
			"8 proofs and probes are running above this command, the most Walden nests" + refused + above +
				strings.Join(eightNames[:7], " > ") + " > " + taskAbove},

		// A value that is not a chain.
		{"a text that is not a chain", "not a chain", everyTask, unreadable("it is not a JSON list of entries", "not a chain")},
		{"a text that is not a chain, for a command that runs probes only", "not a chain", probesOnly, unreadable("it is not a JSON list of entries", "not a chain")},
		{"an entry that names no root", `[{"feature":"todo-app","task":"2"}]`, everyTask, unreadable("entry 1 names no root", `[{"feature":"todo-app","task":"2"}]`)},
		{"a long value is quoted up to 200 bytes", long, everyTask, unreadable("it is not a JSON list of entries", long[:200]+"...")},

		// No chain.
		{"the variable is unset or empty", "", everyTask, ""},
		{"the variable is blank", " ", oneTask, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The answer depends on the value and on the target alone: asked
			// twice, it is the same.
			for range 2 {
				chain, err := Enter(tc.value, tc.target)
				if tc.want != "" {
					if err == nil || err.Error() != tc.want {
						t.Fatalf("Enter refused with\n  %v\nwant\n  %s", err, tc.want)
					}
					if chain != nil {
						t.Errorf("a refused command got the chain %v", chain)
					}
					continue
				}
				if err != nil {
					t.Fatalf("Enter refused a command that runs: %v", err)
				}
				want, parseErr := Parse(tc.value)
				if parseErr != nil || !reflect.DeepEqual(chain, want) {
					t.Errorf("Enter returned the chain %v, want the one of the value, %v (%v)", chain, want, parseErr)
				}
			}
		})
	}
}

func TestChainRoundTrip(t *testing.T) {
	var none Chain
	if got := none.Encode(); got != "" {
		t.Errorf("an empty chain encodes to %q, want no value", got)
	}

	outer := none.Push(Entry{Root: "/repo", Feature: "todo-app", Task: "2"})
	middle := outer.Push(Entry{Root: "/repo", Feature: "billing", Task: "1.1"})
	inner := middle.Push(Entry{Root: "/repo", Probe: "go"})

	// Push adds at the inner end and leaves the chain it was called on.
	if len(none) != 0 || len(outer) != 1 || len(middle) != 2 || len(inner) != 3 {
		t.Fatalf("lengths %d %d %d %d, want 0 1 2 3", len(none), len(outer), len(middle), len(inner))
	}
	sibling := outer.Push(Entry{Root: "/repo", Feature: "other", Task: "9"})
	if middle[1].Feature != "billing" || sibling[1].Feature != "other" {
		t.Errorf("two chains pushed from one share their second entry: %v and %v", middle, sibling)
	}

	const value = `[{"root":"/repo","feature":"todo-app","task":"2"},{"root":"/repo","feature":"billing","task":"1.1"},{"root":"/repo","probe":"go"}]`
	if got := inner.Encode(); got != value {
		t.Errorf("Encode = %s\nwant     %s", got, value)
	}
	back, err := Parse(inner.Encode())
	if err != nil || !reflect.DeepEqual(back, inner) {
		t.Errorf("Parse(Encode) = %v, %v; want %v", back, err, inner)
	}
	if got := inner.String(); got != "task 2 of todo-app in /repo > task 1.1 of billing in /repo > probe go in /repo" {
		t.Errorf("String = %q", got)
	}

	// The chain a command started from travels in its context.
	if got := FromContext(context.Background()); got != nil {
		t.Errorf("a context without a chain gave %v", got)
	}
	if got := FromContext(NewContext(context.Background(), inner)); !reflect.DeepEqual(got, inner) {
		t.Errorf("FromContext = %v, want %v", got, inner)
	}
}

func TestSameRoot(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	twin := filepath.Join(base, "twin")
	for _, dir := range []string{home, twin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	// Root is the spelling an entry carries: absolute, links resolved.
	spelled := Root(home)
	if !filepath.IsAbs(spelled) {
		t.Fatalf("Root(%q) = %q, want an absolute path", home, spelled)
	}
	if got := Root(link); got != spelled {
		t.Errorf("Root of the link is %q, of its directory %q: want one spelling", got, spelled)
	}
	if got := Root(twin); got == spelled {
		t.Errorf("two directories share the spelling %q", got)
	}

	target := func(root string) Target {
		return Target{Root: root, Feature: "todo-app", Task: "2", Proofs: true}
	}
	running := chainValue(t, proofEntry(spelled, "todo-app", "2"))

	// A root reached through a symbolic link is the same root.
	if _, err := Enter(running, target(link)); err == nil {
		t.Error("the command reached its root through a link and was not refused")
	}
	// So is an entry that spells the root another way: the directory decides.
	if _, err := Enter(chainValue(t, proofEntry(link, "todo-app", "2")), target(home)); err == nil {
		t.Error("the entry spells the root through a link and the command was not refused")
	}
	// Two directories that hold the same feature and the same task are not.
	if _, err := Enter(running, target(twin)); err != nil {
		t.Errorf("a command in another directory was refused: %v", err)
	}
	// A root that does not exist is compared by its spelling alone.
	gone := filepath.Join(spelled, "gone")
	if _, err := Enter(chainValue(t, proofEntry(gone, "todo-app", "2")), target(gone)); err == nil {
		t.Error("a root that does not exist was not compared by its spelling")
	}
	if _, err := Enter(chainValue(t, proofEntry(gone, "todo-app", "2")), target(spelled)); err != nil {
		t.Errorf("an entry of a root that does not exist refused a command elsewhere: %v", err)
	}
}
