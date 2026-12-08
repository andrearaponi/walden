package proofchain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filesValue is a value of RootsVar that lists files.
func filesValue(t *testing.T, files ...string) string {
	t.Helper()
	data, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// noteFile makes a note file that holds content.
func noteFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// noteOf reads a note file.
func noteOf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// linkedRoot returns a directory and a spelling of it through a symbolic
// link. Where a link cannot be made, the test that asked is skipped.
func linkedRoot(t *testing.T) (root, link string) {
	t.Helper()
	dir := t.TempDir()
	root = filepath.Join(dir, "root")
	link = filepath.Join(dir, "link")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	return root, link
}

// The tests of the note files set RootsVar themselves: under a portfolio run
// of this release the suite inherits one.

func TestNoteRoot(t *testing.T) {
	t.Run("every listed file gains the root, after what it holds", func(t *testing.T) {
		root := t.TempDir()
		first, second := noteFile(t, "/an/earlier/root\n"), noteFile(t, "")
		t.Setenv(RootsVar, filesValue(t, first, second))
		if err := NoteRoot(root); err != nil {
			t.Fatalf("NoteRoot: %v", err)
		}
		if got, want := noteOf(t, first), "/an/earlier/root\n"+Root(root)+"\n"; got != want {
			t.Errorf("the first file holds %q, want %q", got, want)
		}
		if got, want := noteOf(t, second), Root(root)+"\n"; got != want {
			t.Errorf("the second file holds %q, want %q", got, want)
		}
	})

	t.Run("the root is noted as the chain spells it", func(t *testing.T) {
		root, link := linkedRoot(t)
		spelled := Root(root)
		if !filepath.IsAbs(spelled) || spelled == link {
			t.Fatalf("Root(%q) = %q, want an absolute path that is not the link", root, spelled)
		}
		// Through a symbolic link.
		linked := noteFile(t, "")
		t.Setenv(RootsVar, filesValue(t, linked))
		if err := NoteRoot(link); err != nil {
			t.Fatalf("NoteRoot: %v", err)
		}
		if got := noteOf(t, linked); got != spelled+"\n" {
			t.Errorf("the root reached through a link is noted as %q, want %q", got, spelled+"\n")
		}
		// Relative to the working directory: the note is absolute and
		// names that directory, whatever spelling the process holds of it.
		relative := noteFile(t, "")
		t.Setenv(RootsVar, filesValue(t, relative))
		t.Chdir(root)
		if err := NoteRoot("."); err != nil {
			t.Fatalf("NoteRoot: %v", err)
		}
		line := strings.TrimSuffix(noteOf(t, relative), "\n")
		if !filepath.IsAbs(line) || !sameRoot(line, spelled) {
			t.Errorf("the working directory is noted as %q, want an absolute spelling of %s", line, spelled)
		}
	})

	t.Run("a file that is gone is not created, and the others are noted", func(t *testing.T) {
		root := t.TempDir()
		gone := filepath.Join(t.TempDir(), "gone")
		kept := noteFile(t, "")
		t.Setenv(RootsVar, filesValue(t, gone, kept))
		err := NoteRoot(root)
		if err == nil || !strings.Contains(err.Error(), gone) {
			t.Errorf("NoteRoot returned %v, want an error naming %s", err, gone)
		}
		if _, statErr := os.Stat(gone); !os.IsNotExist(statErr) {
			t.Errorf("the missing file was created: %v", statErr)
		}
		if got := noteOf(t, kept); got != Root(root)+"\n" {
			t.Errorf("the file that exists holds %q, want the root", got)
		}
	})

	t.Run("a value that is not a list", func(t *testing.T) {
		t.Setenv(RootsVar, "not a list")
		if err := NoteRoot(t.TempDir()); err == nil || !strings.Contains(err.Error(), RootsVar) {
			t.Errorf("NoteRoot returned %v, want an error naming %s", err, RootsVar)
		}
	})

	t.Run("without the variable nothing is written", func(t *testing.T) {
		unlisted := noteFile(t, "")
		for _, value := range []string{"", "[]"} {
			t.Setenv(RootsVar, value)
			if err := NoteRoot(t.TempDir()); err != nil {
				t.Errorf("with %q, NoteRoot returned %v", value, err)
			}
		}
		if got := noteOf(t, unlisted); got != "" {
			t.Errorf("a file that no list names holds %q", got)
		}
	})
}

func TestNoteValue(t *testing.T) {
	const own = "/tmp/walden-steps-1/3"
	for _, tc := range []struct{ name, inherited, want string }{
		{"without the variable", "", `["` + own + `"]`},
		{"under a run that listed files", `["/a/1","/b/2"]`, `["/a/1","/b/2","` + own + `"]`},
		{"under a value that is not a list", "not a list", `["` + own + `"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(RootsVar, tc.inherited)
			if got := NoteValue(own); got != tc.want {
				t.Errorf("NoteValue = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNoted(t *testing.T) {
	t.Run("the root, among other lines", func(t *testing.T) {
		root := t.TempDir()
		noted, err := Noted(noteFile(t, "/elsewhere\n"+Root(root)+"\n"), root)
		if err != nil || !noted {
			t.Errorf("Noted = %v, %v, want true", noted, err)
		}
	})
	t.Run("the root asked through a symbolic link", func(t *testing.T) {
		root, link := linkedRoot(t)
		noted, err := Noted(noteFile(t, Root(root)+"\n"), link)
		if err != nil || !noted {
			t.Errorf("Noted = %v, %v, want true", noted, err)
		}
	})
	t.Run("the root written through a symbolic link", func(t *testing.T) {
		root, link := linkedRoot(t)
		noted, err := Noted(noteFile(t, link+"\n"), root)
		if err != nil || !noted {
			t.Errorf("Noted = %v, %v, want true", noted, err)
		}
	})
	t.Run("another root", func(t *testing.T) {
		noted, err := Noted(noteFile(t, Root(t.TempDir())+"\n"), t.TempDir())
		if err != nil || noted {
			t.Errorf("Noted = %v, %v, want false", noted, err)
		}
	})
	t.Run("an empty file", func(t *testing.T) {
		noted, err := Noted(noteFile(t, ""), t.TempDir())
		if err != nil || noted {
			t.Errorf("Noted = %v, %v, want false", noted, err)
		}
	})
	t.Run("a file that is gone", func(t *testing.T) {
		if _, err := Noted(filepath.Join(t.TempDir(), "gone"), t.TempDir()); err == nil {
			t.Error("Noted returned no error for a file that is gone")
		}
	})
}
