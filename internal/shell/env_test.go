package shell

import (
	"context"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// environmentLines sorts the lines of an environment, one entry a line, and
// drops the empty ones a value that ends with a newline would leave.
func environmentLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	sort.Strings(lines)
	return lines
}

// environmentOf is the environment a real process receives under ctx.
func environmentOf(t *testing.T, ctx context.Context) []string {
	t.Helper()
	response, err := NewExecRunner().Run(ctx, "env")
	if err != nil || response.ExitCode != 0 {
		t.Fatalf("env: %v, exit %d, %s", err, response.ExitCode, response.Stderr)
	}
	return environmentLines(response.Stdout)
}

// requireEnvironment compares two environments and names only the keys that
// differ: the values of a developer's environment do not belong in a log.
func requireEnvironment(t *testing.T, got, want []string) {
	t.Helper()
	if reflect.DeepEqual(got, want) {
		return
	}
	key := func(line string) string {
		name, _, _ := strings.Cut(line, "=")
		return name
	}
	count := map[string]int{}
	for _, line := range got {
		count[line]++
	}
	for _, line := range want {
		count[line]--
	}
	var extra, missing []string
	for line, n := range count {
		switch {
		case n > 0:
			extra = append(extra, key(line))
		case n < 0:
			missing = append(missing, key(line))
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	t.Errorf("the process received another environment: entries it should not have for %v, entries it lacks for %v", extra, missing)
}

func TestRunHandsEnvironment(t *testing.T) {
	t.Setenv("WALDEN_TEST_INHERITED", "from the parent")
	t.Setenv("WALDEN_TEST_REPLACED", "from the parent")

	t.Run("without entries the environment is the one of this process", func(t *testing.T) {
		if entries := EnvFrom(context.Background()); entries != nil {
			t.Fatalf("a context without entries carries %v", entries)
		}
		requireEnvironment(t, environmentOf(t, context.Background()), environmentLines(strings.Join(os.Environ(), "\n")))
	})

	t.Run("entries reach the process, a later one wins, the rest is inherited", func(t *testing.T) {
		first := WithEnv(context.Background(), "WALDEN_TEST_ADDED=first", "WALDEN_TEST_REPLACED=from the context")
		second := WithEnv(first, "WALDEN_TEST_ADDED=second")
		if got, want := EnvFrom(second), []string{"WALDEN_TEST_ADDED=first", "WALDEN_TEST_REPLACED=from the context", "WALDEN_TEST_ADDED=second"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("EnvFrom = %v, want %v", got, want)
		}
		if got := EnvFrom(first); len(got) != 2 {
			t.Fatalf("adding entries changed the context they were added to: %v", got)
		}

		var want []string
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "WALDEN_TEST_REPLACED=") {
				want = append(want, entry)
			}
		}
		want = append(want, "WALDEN_TEST_REPLACED=from the context", "WALDEN_TEST_ADDED=second")
		requireEnvironment(t, environmentOf(t, second), environmentLines(strings.Join(want, "\n")))
	})
}
