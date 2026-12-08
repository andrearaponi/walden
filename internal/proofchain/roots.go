package proofchain

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// RootsVar names the files in which every Walden command started under a
// step of a portfolio run notes the root it runs in. Its value is a JSON list
// of paths. A portfolio run started under such a step adds the file of its
// own step to the list it inherited, so every run above a command learns
// where the command ran.
const RootsVar = "WALDEN_PROOF_ROOTS"

// NoteRoot appends root, spelled as the entries of a chain spell it, to
// every file that RootsVar lists. It appends and never creates: the run that
// listed a file made it before its step started, and a file that is gone
// tells that run to lend nothing. The error is the first file that could not
// be written; the other files are still noted.
func NoteRoot(root string) error {
	files, err := noteFiles(os.Getenv(RootsVar))
	if err != nil {
		return err
	}
	line := Root(root) + "\n"
	var first error
	for _, path := range files {
		if err := appendLine(path, line); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// NoteValue is the value of RootsVar for a step whose own file is path: the
// list inherited from the environment, with path added last. An inherited
// value that is not a list is dropped.
func NoteValue(path string) string {
	files, _ := noteFiles(os.Getenv(RootsVar))
	payload, _ := json.Marshal(append(files, path))
	return string(payload)
}

// Noted reports whether the file at path names root, compared as the chain
// compares roots. The error says that the file cannot be read.
func Noted(path, root string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	want := Root(root)
	for line := range strings.SplitSeq(string(data), "\n") {
		if line != "" && sameRoot(line, want) {
			return true, nil
		}
	}
	return false, nil
}

// noteFiles reads a value of RootsVar. An empty value lists no file.
func noteFiles(value string) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	var files []string
	if err := json.Unmarshal([]byte(value), &files); err != nil {
		return nil, fmt.Errorf("%s is not a list of files: %w", RootsVar, err)
	}
	return files, nil
}

// appendLine adds a line to a file that exists.
func appendLine(path, line string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString(line)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
