// Package proofchain names the proofs and probes that are running above a
// process. Walden hands the chain to every proof step and environment probe
// it starts, in an environment variable, and refuses a command that would run
// a proof or a probe already in it.
package proofchain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EnvVar carries the chain from a Walden command to what its steps start.
const EnvVar = "WALDEN_PROOF_CHAIN"

// Limit is the number of entries a chain may hold. A command that starts from
// a chain of Limit entries is refused.
const Limit = 8

// Entry is one proof or one probe that is running. A proof names its root,
// feature and task; a probe names its root and its own name.
type Entry struct {
	Root    string `json:"root"`
	Feature string `json:"feature,omitempty"`
	Task    string `json:"task,omitempty"`
	Probe   string `json:"probe,omitempty"`
}

func (e Entry) isProbe() bool { return e.Probe != "" }

func (e Entry) String() string {
	if e.isProbe() {
		return fmt.Sprintf("probe %s in %s", e.Probe, e.Root)
	}
	return fmt.Sprintf("task %s of %s in %s", e.Task, e.Feature, e.Root)
}

// Chain lists the running proofs and probes, outermost first.
type Chain []Entry

func (c Chain) String() string {
	parts := make([]string, len(c))
	for i, entry := range c {
		parts[i] = entry.String()
	}
	return strings.Join(parts, " > ")
}

// Parse reads the value of EnvVar. An empty value is no chain. A value that
// is not a list of well-formed entries is an error: a command that would run
// proofs must not guess what is running above it. A field it does not know is
// passed over, so that a later release can add one.
func Parse(value string) (Chain, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var chain Chain
	if err := json.Unmarshal([]byte(value), &chain); err != nil {
		return nil, errors.New("it is not a JSON list of entries")
	}
	for i, entry := range chain {
		proof := entry.Feature != "" && entry.Task != ""
		switch {
		case entry.Root == "":
			return nil, fmt.Errorf("entry %d names no root", i+1)
		case entry.isProbe() && (entry.Feature != "" || entry.Task != ""):
			return nil, fmt.Errorf("entry %d names both a probe and a task", i+1)
		case !entry.isProbe() && !proof:
			return nil, fmt.Errorf("entry %d names neither a probe nor a feature with a task", i+1)
		}
	}
	return chain, nil
}

// Encode renders the chain as the value of EnvVar.
func (c Chain) Encode() string {
	if len(c) == 0 {
		return ""
	}
	data, _ := json.Marshal(c)
	return string(data)
}

// Push returns the chain with one more entry at its inner end.
func (c Chain) Push(entry Entry) Chain {
	return append(append(Chain(nil), c...), entry)
}

// Root is the spelling of a root that entries carry: absolute, with symbolic
// links resolved where the directory can be read.
func Root(root string) string {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	return root
}

// sameRoot tells whether two spellings name one directory. Where the
// spellings differ the file system decides, as on a volume that folds case.
func sameRoot(a, b string) bool {
	if a == b {
		return true
	}
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(first, second)
}

// Target is what a command is about to run in a root. Task empty means every
// leaf task of Feature; Feature empty means every feature of the root. A
// command that runs probes and no proof has Proofs false.
type Target struct {
	Root    string
	Feature string
	Task    string
	Proofs  bool
}

// valueShown bounds the part of an unreadable value that an error quotes.
const valueShown = 200

// Enter reads the chain a command starts from, the value of EnvVar, and
// refuses the command when it would run a proof or a probe that is already
// running above it. The answer depends on the value and on the target alone;
// two spellings of a root are compared through the file system.
func Enter(value string, target Target) (Chain, error) {
	chain, err := Parse(value)
	if err != nil {
		shown := value
		if len(shown) > valueShown {
			shown = shown[:valueShown] + "..."
		}
		return nil, fmt.Errorf("%s does not hold a chain of proofs (%v): refused, nothing was run. Its value: %s. Walden sets the variable for the steps it starts; unset it to run this command on its own", EnvVar, err, strconv.Quote(shown))
	}
	if len(chain) >= Limit {
		return nil, refusal(fmt.Sprintf("%d proofs and probes are running above this command, the most Walden nests", len(chain)), chain, "")
	}
	root := Root(target.Root)
	for _, entry := range chain {
		if !sameRoot(entry.Root, root) {
			continue
		}
		if entry.isProbe() {
			return nil, refusal(
				fmt.Sprintf("environment probe %q of this repository started this command, which would run the probe again", entry.Probe),
				chain, "Remove the Walden command from the probe in .walden/environment.md")
		}
		if !target.Proofs {
			continue
		}
		wholeRoot := target.Feature == ""
		wholeFeature := target.Feature == entry.Feature && target.Task == ""
		sameTask := target.Feature == entry.Feature && target.Task == entry.Task
		if wholeRoot || wholeFeature || sameTask {
			return nil, refusal(
				fmt.Sprintf("task %s of %s is running its proof above this command, which would run that proof again", entry.Task, entry.Feature),
				chain, fmt.Sprintf("In the plan, remove the step or narrow it to walden verify %s --task <another task>", entry.Feature))
		}
	}
	return chain, nil
}

// refusal words the error of a refused command: what is running, that
// nothing was run, the chain from its outermost entry, what to change.
func refusal(reason string, chain Chain, remedy string) error {
	text := reason + ": refused, nothing was run. Running above this command, outermost first: " + chain.String()
	if remedy != "" {
		text += ". " + remedy
	}
	return errors.New(text)
}

type contextKey struct{}

// NewContext returns a context that carries the chain a command started from.
func NewContext(ctx context.Context, chain Chain) context.Context {
	return context.WithValue(ctx, contextKey{}, chain)
}

// FromContext returns the chain a command started from.
func FromContext(ctx context.Context) Chain {
	chain, _ := ctx.Value(contextKey{}).(Chain)
	return chain
}
