package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
)

// TestCommandNotesItsRoot runs commands under a list of note files, as a
// step of a portfolio run starts them: each command notes its working
// directory, whatever it then does.
func TestCommandNotesItsRoot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := proofchain.Root(dir)
	listing := func(files ...string) string {
		data, err := json.Marshal(files)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	emptyNote := func(t *testing.T) string {
		t.Helper()
		note := filepath.Join(t.TempDir(), "note")
		if err := os.WriteFile(note, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return note
	}
	const warning = "warning: cannot tell the portfolio run above this command that it runs here: "

	// The control: the command outside a step of a portfolio run. It writes
	// to no file and prints no warning.
	unlisted := emptyNote(t)
	t.Setenv(proofchain.RootsVar, "")
	controlCode, controlOut, controlErr := textRun("version")
	if controlCode != 0 || controlErr != "" {
		t.Fatalf("version exited %d with %q on standard error", controlCode, controlErr)
	}
	if data, _ := os.ReadFile(unlisted); len(data) != 0 {
		t.Errorf("without the variable a file gained %q", data)
	}

	t.Run("a listed file gains the root of every command", func(t *testing.T) {
		note := emptyNote(t)
		t.Setenv(proofchain.RootsVar, listing(note))
		if code, stdout, stderr := textRun("version"); code != controlCode || stdout != controlOut || stderr != "" {
			t.Fatalf("version exited %d with %q and %q, want what it prints without the variable", code, stdout, stderr)
		}
		// validate fails in a directory that holds no specification, and
		// still notes where it ran.
		if code, _, stderr := textRun("validate"); code == 0 || strings.Contains(stderr, warning) {
			t.Fatalf("validate exited %d with %q, want a failure and no warning about the note", code, stderr)
		}
		data, _ := os.ReadFile(note)
		if got, want := string(data), root+"\n"+root+"\n"; got != want {
			t.Errorf("the note holds %q, want %q: one line per command", got, want)
		}
	})

	t.Run("a listed file that is gone: the command warns and goes on", func(t *testing.T) {
		gone := filepath.Join(t.TempDir(), "gone")
		t.Setenv(proofchain.RootsVar, listing(gone))
		code, stdout, stderr := textRun("version")
		if code != controlCode || stdout != controlOut {
			t.Errorf("version exited %d with %q, want %d with %q", code, stdout, controlCode, controlOut)
		}
		if !strings.HasPrefix(stderr, warning) || !strings.Contains(stderr, gone) || strings.Count(stderr, "\n") != 1 {
			t.Errorf("standard error holds %q, want one line: the warning naming %s", stderr, gone)
		}
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("the file was created: %v", err)
		}
	})
}
