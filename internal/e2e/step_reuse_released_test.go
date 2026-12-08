package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
)

// releasedBinary builds the Walden of a release from the archive of its tag,
// with the build command of the release workflow and without the network. A
// clone that does not hold the tag skips the test.
func releasedBinary(t *testing.T, tag string) string {
	t.Helper()
	requireGit(t)
	_, source, _, _ := runtime.Caller(0)
	repository := filepath.Clean(filepath.Join(filepath.Dir(source), "../.."))
	if err := exec.Command("git", "-C", repository, "rev-parse", "--quiet", "--verify", "refs/tags/"+tag+"^{commit}").Run(); err != nil {
		t.Skipf("this clone holds no tag %s: the release cannot be built from it", tag)
	}
	work := t.TempDir()
	sources := filepath.Join(work, "source")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var archive, failure bytes.Buffer
	export := exec.CommandContext(ctx, "git", "-C", repository, "archive", "--format=tar", tag)
	export.Stdout, export.Stderr = &archive, &failure
	if err := export.Run(); err != nil {
		t.Fatalf("archive %s: %v\n%s", tag, err, failure.String())
	}
	unpack(t, &archive, sources)

	binary := filepath.Join(work, "walden-"+tag)
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-ldflags", "-X github.com/andrearaponi/walden/internal/app.Version="+tag, "-o", binary, "./cmd/walden")
	build.Dir = sources
	// The module has no dependency: neither a proxy nor another toolchain
	// is needed, and none is asked for.
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off")
	if printed, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", tag, err, printed)
	}
	// The binary is the release: it answers with its tag.
	if version := diagnosticsNativeJSON(t, binary, work, 0, "version"); !strings.HasPrefix(version.Summary, "walden "+tag+" ") {
		t.Fatalf("the binary built from %s answers %q", tag, version.Summary)
	}
	return binary
}

// unpack writes the files and the directories of a tar archive under a new
// directory.
func unpack(t *testing.T, archive io.Reader, directory string) {
	t.Helper()
	reader := tar.NewReader(archive)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("read the archive: %v", err)
		}
		if header.Typeflag != tar.TypeDir && header.Typeflag != tar.TypeReg {
			// The comment that names the commit, and what a build does not
			// read.
			continue
		}
		if !filepath.IsLocal(header.Name) {
			t.Fatalf("the archive holds %q, outside its directory", header.Name)
		}
		target := filepath.Join(directory, filepath.FromSlash(header.Name))
		if header.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatalf("unpack %s: %v", header.Name, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatalf("unpack %s: %v", header.Name, err)
		}
		data, err := io.ReadAll(reader)
		if err == nil {
			err = os.WriteFile(target, data, 0o644)
		}
		if err != nil {
			t.Fatalf("unpack %s: %v", header.Name, err)
		}
	}
}

// reusedName is the name of an execution in the text of a ledger, with the
// comma that ends the field before it: the name is the last field of its
// step.
var reusedName = regexp.MustCompile(`,\s*"reused_from": \{[^{}]*\}`)

// withoutNames copies a repository and removes every name of an execution
// from the text of its ledgers: the copy differs from the repository by
// nothing else. It fails the test unless it removed as many names as wanted.
func withoutNames(t *testing.T, root string, want int) string {
	t.Helper()
	copyOf := copyRepo(t, root)
	removed := 0
	for _, name := range portfolioNames {
		path := evidence.DocumentPath(copyOf, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read the ledger of %s: %v", name, err)
		}
		removed += len(reusedName.FindAll(data, -1))
		stripped := reusedName.ReplaceAll(data, nil)
		if !json.Valid(stripped) || bytes.Contains(stripped, []byte("reused_from")) {
			t.Fatalf("the ledger of %s without its names is not a ledger:\n%s", name, stripped)
		}
		if err := os.WriteFile(path, stripped, 0o644); err != nil {
			t.Fatalf("write the ledger of %s: %v", name, err)
		}
	}
	if removed != want {
		t.Fatalf("the ledgers held %d names of executions, want %d", removed, want)
	}
	return copyOf
}

func TestReleasedBinariesReadReusedSteps(t *testing.T) {
	outsideAChain(t)
	// The releases that read the ledgers of this one. walden trace came
	// with v0.16.0.
	releases := []struct {
		tag   string
		trace bool
	}{{"v0.15.0", false}, {"v0.17.0", true}}
	released := map[string]string{}
	for _, release := range releases {
		released[release.tag] = releasedBinary(t, release.tag)
	}
	binary := diagnosticsNativeCLI(t)

	// sameWithoutNames fails the test unless every release reads the
	// repository as it reads the copy without the names: the same binary and
	// the same command on both, so the same derivation. The states are the
	// ones wanted, and they are as many as the commands of the release read.
	sameWithoutNames := func(t *testing.T, root, plain string, want func(reading) string) {
		t.Helper()
		for _, release := range releases {
			old := released[release.tag]
			count := map[bool]int{false: 12, true: 24}[release.trace]
			for label, dir := range map[string]string{"with the names": root, "without the names": plain} {
				readings := ledgerReadings(t, old, dir, release.trace)
				if len(readings) != count {
					t.Errorf("%s, %s: %d states read, want %d: %v", release.tag, label, len(readings), count, readings)
				}
				for read, got := range readings {
					if got != want(read) {
						t.Errorf("%s, %s: %+v reads %s, want %s", release.tag, label, read, got, want(read))
					}
				}
			}
			for _, args := range ledgerReaders(release.trace) {
				if got, wanted := printedBy(t, old, root, args...), printedBy(t, old, plain, args...); got != wanted {
					t.Errorf("%s: walden %s differs from the copy without the names:\n%s\nwant:\n%s", release.tag, strings.Join(args, " "), got, wanted)
				}
			}
		}
	}

	t.Run("a v1alpha2 ledger", func(t *testing.T) {
		out := t.TempDir()
		// The run of TestPortfolioReusesAcrossFeatures.
		root := stalePortfolio(t, binary, out, sharedLeaves(out))
		diagnosticsNativeJSON(t, binary, root, 0, "verify")
		requireReusedRecords(t, root, lineStep(out, "shared"))
		for _, name := range portfolioNames {
			if version := ledgerFile(t, root, name)["schema_version"]; version != "v1alpha2" {
				t.Errorf("the ledger of %s reads schema %v, want v1alpha2", name, version)
			}
		}
		sameWithoutNames(t, root, withoutNames(t, root, 5), func(reading) string { return evidence.StateVerified })

		// A named run of v0.17.0 writes the fields it knows. The ledger it
		// rewrites holds no name afterwards, the record it did not prove
		// again included, and the other ledgers are as they were.
		before := ledgersOf(t, root)
		forgetLines(t, out)
		if stdout, stderr, code := diagnosticsNativeRun(t, released["v0.17.0"], root, "verify", "zzz", "--task", "1.1"); code != 0 {
			t.Fatalf("v0.17.0: walden verify zzz --task 1.1 exited %d:\n%s%s", code, stdout, stderr)
		}
		if got := logLines(t, out); !reflect.DeepEqual(got, []string{"shared"}) {
			t.Errorf("v0.17.0 ran the steps %v, want the one of its task", got)
		}
		after := ledgersOf(t, root)
		if strings.Contains(after["zzz"], "reused_from") {
			t.Errorf("the ledger that v0.17.0 rewrote holds a name:\n%s", after["zzz"])
		}
		for _, name := range []string{"aaa", "ledger-demo"} {
			if after[name] != before[name] || !strings.Contains(after[name], "reused_from") {
				t.Errorf("the ledger of %s, which v0.17.0 did not rewrite, changed or holds no name", name)
			}
		}
		for label, reader := range map[string]string{"v0.17.0": released["v0.17.0"], "this binary": binary} {
			readings := ledgerReadings(t, reader, root, true)
			for read, got := range readings {
				if got != evidence.StateVerified {
					t.Errorf("after the rewrite, %s: %+v reads %s, want verified", label, read, got)
				}
			}
			if len(readings) != 24 {
				t.Errorf("after the rewrite, %s: %d states read, want 24", label, len(readings))
			}
		}
	})

	t.Run("a v1alpha3 ledger", func(t *testing.T) {
		out := t.TempDir()
		shared := lineStep(out, "shared")
		// The delivery task of the last feature is followed by a task that
		// shares its step with the first feature.
		root := portfolioRepo(t, binary, out, map[string][]proofLeaf{
			"aaa": {{done: true, argv: shared}, {done: true, argv: lineStep(out, "aaa-2")}},
			"zzz": {{done: true, delivery: true, argv: lineStep(out, "zzz-delivery")}, {done: true, argv: shared}},
		})
		gitIn(t, root, "add", "-A")
		gitIn(t, root, "commit", "-qm", "the delivery")
		result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

		if got, want := logLines(t, out), []string{"shared", "aaa-2", "ledger-demo-1", "ledger-demo-2", "zzz-delivery"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the steps ran as %v, want %v", got, want)
		}
		requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "zzz=proven")
		ledger := ledgerFile(t, root, "zzz")
		if version := ledger["schema_version"]; version != "v1alpha3" {
			t.Errorf("the ledger of zzz reads schema %v, want v1alpha3", version)
		}
		tasks, _ := ledger["tasks"].(map[string]any)
		delivery, _ := tasks["1.1"].(map[string]any)
		if delivery["attestation"] == nil {
			t.Errorf("the record of the delivery task holds no attestation: %v", delivery)
		}
		if step := ledgerSteps(t, root, "zzz", "1.1")[0]; step["reused_from"] != nil {
			t.Errorf("the step of the delivery proof names an execution: %v", step)
		}
		if step := ledgerSteps(t, root, "zzz", "1.2")[0]; !reflect.DeepEqual(step["reused_from"], wireValue(t, firstShared)) {
			t.Errorf("the step after the delivery task is recorded as %v, want the name of %+v", step, firstShared)
		}

		sameWithoutNames(t, root, withoutNames(t, root, 1), func(read reading) string {
			if read.feature == "zzz" && read.task == "1.1" {
				return evidence.StateDelivered
			}
			return evidence.StateVerified
		})
	})
}
