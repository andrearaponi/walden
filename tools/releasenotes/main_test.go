package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// notes is a RELEASE_NOTES.md of three releases. The middle one quotes,
// inside a fence, a line that reads like the heading of a release.
const notes = "## Walden v1.2.0\n\nThe newest.\n\n### A part\n\nText.\n\n" +
	"## Walden v1.1.0\n\nThe middle one.\n\n```\n## Walden v9.9.9\n```\n\n" +
	"## Walden v1.0.0\n\nThe oldest.\n"

func TestSection(t *testing.T) {
	for _, tc := range []struct{ version, want string }{
		{"v1.2.0", "## Walden v1.2.0\n\nThe newest.\n\n### A part\n\nText.\n"},
		{"v1.1.0", "## Walden v1.1.0\n\nThe middle one.\n\n```\n## Walden v9.9.9\n```\n"},
		{"v1.0.0", "## Walden v1.0.0\n\nThe oldest.\n"},
	} {
		got, err := section(notes, tc.version)
		if err != nil {
			t.Errorf("%s: %v", tc.version, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: the section is\n%q\nwant\n%q", tc.version, got, tc.want)
		}
	}

	// A heading is its whole line: v0.1.1 does not head the section of
	// v0.1.10, in either order.
	for _, notes := range []string{
		"## Walden v0.1.10\n\nTen.\n\n## Walden v0.1.1\n\nOne.\n",
		"## Walden v0.1.1\n\nOne.\n\n## Walden v0.1.10\n\nTen.\n",
	} {
		for version, want := range map[string]string{
			"v0.1.1":  "## Walden v0.1.1\n\nOne.\n",
			"v0.1.10": "## Walden v0.1.10\n\nTen.\n",
		} {
			if got, err := section(notes, version); err != nil || got != want {
				t.Errorf("%s in %q: the section is %q and the error %v, want %q", version, notes, got, err, want)
			}
		}
	}
}

func TestSectionRefuses(t *testing.T) {
	long := "## Walden v2.0.0\n\n" + strings.Repeat("é", bodyLimit) + "\n"
	for _, tc := range []struct {
		name, notes, version, want string
	}{
		{"a version without a section", notes, "v1.3.0", `no section is headed "## Walden v1.3.0"`},
		{"a version that only begins a heading", notes, "v1.2", `no section is headed "## Walden v1.2"`},
		{"a heading quoted inside a fence", notes, "v9.9.9", `no section is headed "## Walden v9.9.9"`},
		{"a heading written twice", notes + "\n## Walden v1.1.0\n\nAgain.\n", "v1.1.0", `"## Walden v1.1.0" heads more than one section`},
		{"a section longer than a release body", long, "v2.0.0", "the notes of v2.0.0 hold 125019 characters, more than the 125000 of a GitHub release"},
	} {
		got, err := section(tc.notes, tc.version)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: section returned %q and the error %v, want the error %q", tc.name, got, err, tc.want)
		}
	}
}

func TestRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "RELEASE_NOTES.md")
	if err := os.WriteFile(path, []byte(notes), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		args       []string
		code       int
		out, error string
		prefix     bool // the error ends with a message of the system
	}{
		{"the notes of one release", []string{"v1.1.0", path}, 0, "## Walden v1.1.0\n\nThe middle one.\n\n```\n## Walden v9.9.9\n```\n", "", false},
		{"a release without notes", []string{"v1.3.0", path}, 1, "", "releasenotes: " + path + `: no section is headed "## Walden v1.3.0"` + "\n", false},
		{"a file that does not exist", []string{"v1.1.0", path + ".missing"}, 1, "", "releasenotes: open " + path + ".missing: ", true},
		{"no file", []string{"v1.1.0"}, 2, "", "usage: releasenotes <version> <notes file>\n", false},
	} {
		var stdout, stderr bytes.Buffer
		code := run(tc.args, &stdout, &stderr)
		message := stderr.String()
		if tc.prefix && strings.HasPrefix(message, tc.error) {
			message = tc.error
		}
		if code != tc.code || stdout.String() != tc.out || message != tc.error {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q",
				tc.name, code, stdout.String(), stderr.String(), tc.code, tc.out, tc.error)
		}
	}
}

// The notes of the release that RELEASE_NOTES.md opens with fit in the body
// of a GitHub release, and are the top of the file.
func TestTheNotesOfTheCurrentRelease(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "RELEASE_NOTES.md"))
	if err != nil {
		t.Fatal(err)
	}
	file := string(data)
	match := regexp.MustCompile(`^## Walden (v[0-9]+\.[0-9]+\.[0-9]+)\n`).FindStringSubmatch(file)
	if match == nil {
		t.Fatal("RELEASE_NOTES.md does not begin with the heading of a release")
	}
	body, err := section(file, match[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(file, strings.TrimSuffix(body, "\n")) || len(body) < 100 {
		t.Errorf("the notes of %s are not the top of RELEASE_NOTES.md: %d bytes", match[1], len(body))
	}
}

// The release workflow publishes, as the body of the release, the notes
// that this command extracts for the tag.
func TestTheReleaseWorkflowPublishesTheNotesOfItsTag(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	_, publish, found := strings.Cut(workflow, "\n  publish:\n")
	if !found {
		t.Fatal("release.yml has no publish job")
	}
	const extract = `run: go run ./tools/releasenotes "${GITHUB_REF_NAME}" RELEASE_NOTES.md > release-body.md`
	steps := []string{"uses: actions/setup-go@v5", extract, "uses: actions/download-artifact@v4", "body_path: release-body.md"}
	at := 0
	for _, step := range steps {
		i := strings.Index(publish[at:], step)
		if i < 0 {
			t.Fatalf("the publish job does not run, in this order: %q", steps)
		}
		at += i + len(step)
	}
	if strings.Contains(workflow, "body_path: RELEASE_NOTES.md") {
		t.Error("release.yml still publishes the whole RELEASE_NOTES.md")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root not found")
		}
		dir = parent
	}
}
