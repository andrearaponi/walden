package e2e

import (
	"strings"
	"testing"
)

// The tests of this package compare what the compiled CLI reports with what
// the test process recorded through the same code, so both must run as a
// source build. Go stamps a binary built in a checkout that stands on a
// release tag with that tag, and Walden reports the stamp as its version: the
// release workflow runs the suite in such a checkout.
func TestNativeCLIIsASourceBuild(t *testing.T) {
	binary := diagnosticsNativeCLI(t)
	result := diagnosticsNativeJSON(t, binary, t.TempDir(), 0, "version")
	if !strings.HasPrefix(result.Summary, "walden dev ") {
		t.Fatalf("the CLI under test reports %q, want the version of a source build: build it without the stamp of the checkout", result.Summary)
	}
}
