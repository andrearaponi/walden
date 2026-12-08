// Command releasenotes prints the notes of one release: the section of
// RELEASE_NOTES.md headed "## Walden <version>", up to the heading of the
// next release. The release workflow publishes it as the body of the GitHub
// release, which keeps at most 125,000 characters: the whole file outgrew
// that limit with v0.17.0. It is stdlib-only, like the site generator.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// bodyLimit is the most characters GitHub keeps in the body of a release.
const bodyLimit = 125000

// heading opens the notes of each release in RELEASE_NOTES.md.
const heading = "## Walden "

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: releasenotes <version> <notes file>")
		return 2
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "releasenotes: %v\n", err)
		return 1
	}
	body, err := section(string(data), args[0])
	if err != nil {
		fmt.Fprintf(stderr, "releasenotes: %s: %v\n", args[1], err)
		return 1
	}
	_, _ = io.WriteString(stdout, body)
	return 0
}

// section returns the notes of version: its heading and every line after it
// up to the heading of the next release, without the blank lines between the
// two. A line inside a fenced block is never a heading.
func section(notes, version string) (string, error) {
	want := heading + version
	lines := strings.SplitAfter(notes, "\n")
	start, end := -1, len(lines)
	fenced := false
	for i, line := range lines {
		text := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if strings.HasPrefix(strings.TrimLeft(text, " "), "```") {
			fenced = !fenced
		}
		if fenced || !strings.HasPrefix(text, heading) {
			continue
		}
		switch {
		case text == want && start >= 0:
			return "", fmt.Errorf("%q heads more than one section", want)
		case text == want:
			start = i
		case start >= 0 && end == len(lines):
			end = i
		}
	}
	if start < 0 {
		return "", fmt.Errorf("no section is headed %q", want)
	}
	body := strings.TrimRight(strings.Join(lines[start:end], ""), "\r\n") + "\n"
	if n := utf8.RuneCountInString(body); n > bodyLimit {
		return "", fmt.Errorf("the notes of %s hold %d characters, more than the %d of a GitHub release", version, n, bodyLimit)
	}
	return body, nil
}
