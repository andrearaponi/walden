package workflow

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
)

// counterClock is a clock that advances one second at each reading, and the
// number of its readings.
func counterClock() (func() time.Time, *int) {
	readings := 0
	return func() time.Time {
		readings++
		return time.Unix(0, 0).Add(time.Duration(readings) * time.Second)
	}, &readings
}

// dropRecords removes the records of some tasks from the ledger of a feature:
// the tasks are completed and read unrecorded, so a run selects them.
func dropRecords(t *testing.T, root, name string, ids ...string) {
	t.Helper()
	ledger := loadLedger(t, root, name)
	for _, id := range ids {
		delete(ledger.Tasks, id)
	}
	if err := evidence.Save(root, ledger); err != nil {
		t.Fatalf("save the ledger of %s: %v", name, err)
	}
}

// durationsPortfolio holds a feature for each outcome. alpha has three tasks
// on the tree the run finds, the second verified between two to prove. beta
// has nothing to prove. The ledger of c-blocked cannot be read. delta and
// omega hold two stale tasks each. It returns the identity runner of the
// run, whose listing the first proof of delta changes.
func durationsPortfolio(t *testing.T) (string, *captureListings) {
	t.Helper()
	root := stalePortfolio(t, "delta", "omega")
	completeFeature(t, root, "alpha", 3)
	dropRecords(t, root, "alpha", "1", "3")
	completeFeature(t, root, "beta", 1)
	completeFeature(t, root, "c-blocked", 1)
	conflictLedger(t, root, "c-blocked")
	captures := &captureListings{listings: []string{identityAfter}}
	overrideIdentityRunner(t, captures)
	return root, captures
}

func TestPortfolioDurations(t *testing.T) {
	proofs := func(captures *captureListings, ran *[]string) shell.Runner {
		return runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
			target := args[len(args)-1]
			*ran = append(*ran, target)
			if target == "./delta/pkg1" {
				captures.listings = []string{identityLater}
			}
			return shell.Response{Stdout: "ok"}, nil
		})
	}
	wantRan := []string{"./alpha/pkg1", "./alpha/pkg3", "./delta/pkg1"}
	wantOutcomes := []string{"alpha=proven", "beta=nothing-to-verify", "c-blocked=blocked", "delta=failed", "omega=not-run"}
	// The tasks whose proof ran, by feature: the only ones with a duration.
	proven := map[string][]string{"alpha": {"1", "3"}, "delta": {"1"}}

	root, captures := durationsPortfolio(t)
	clock, readings := counterClock()
	ran := []string{}
	result, err := VerifyPortfolio(context.Background(), root, false, false, proofs(captures, &ran), PortfolioOptions{Now: clock})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	if !reflect.DeepEqual(ran, wantRan) {
		t.Fatalf("proofs ran as %v, want %v", ran, wantRan)
	}
	requireOutcomes(t, "under the counter clock", result, wantOutcomes...)
	total := time.Duration(0)
	for _, feature := range result.Features {
		ids := []string{}
		for _, outcome := range feature.Result.Outcomes {
			ids = append(ids, outcome.TaskID)
			// A proof lasts from one reading of the clock to the next.
			if outcome.Elapsed == nil || *outcome.Elapsed != time.Second {
				t.Errorf("%s task %s: duration %v, want 1s", feature.Name, outcome.TaskID, outcome.Elapsed)
			}
		}
		if want := proven[feature.Name]; len(ids) != len(want) || (len(want) > 0 && !reflect.DeepEqual(ids, want)) {
			t.Errorf("%s: tasks with a duration = %v, want %v", feature.Name, ids, want)
		}
		switch elapsed := feature.Elapsed; {
		case len(proven[feature.Name]) == 0:
			// Nothing is timed where no proof ran.
			if elapsed != nil {
				t.Errorf("%s: duration %v, want none: no proof of it ran", feature.Name, *elapsed)
			}
		case elapsed == nil:
			t.Errorf("%s: no duration, and %d of its proofs ran", feature.Name, len(proven[feature.Name]))
		case *elapsed < time.Duration(len(proven[feature.Name]))*time.Second || *elapsed%time.Second != 0:
			t.Errorf("%s: duration %v, want whole seconds of the clock, no fewer than its %d proofs", feature.Name, *elapsed, len(proven[feature.Name]))
		default:
			total += *elapsed
		}
	}
	// The run lasts from its first reading of the clock to its last.
	if want := time.Duration(*readings-1) * time.Second; result.Elapsed != want || result.Elapsed < total {
		t.Errorf("the run: duration %v, want %v, from the first of the %d readings to the last, and no less than its features, %v", result.Elapsed, want, *readings, total)
	}

	// The clock changes no outcome: the same run under the real one.
	root, captures = durationsPortfolio(t)
	ran = []string{}
	real, err := VerifyPortfolio(context.Background(), root, false, false, proofs(captures, &ran), PortfolioOptions{})
	if err != nil {
		t.Fatalf("the run under the real clock: %v", err)
	}
	if !reflect.DeepEqual(ran, wantRan) {
		t.Fatalf("under the real clock proofs ran as %v, want %v", ran, wantRan)
	}
	requireOutcomes(t, "under the real clock", real, wantOutcomes...)
	for _, feature := range real.Features {
		if timed := feature.Elapsed != nil; timed != (len(proven[feature.Name]) > 0) {
			t.Errorf("under the real clock %s has a duration = %v, and %d of its proofs ran", feature.Name, timed, len(proven[feature.Name]))
		}
		for _, outcome := range feature.Result.Outcomes {
			if outcome.Elapsed == nil {
				t.Errorf("under the real clock %s task %s has no duration", feature.Name, outcome.TaskID)
			}
		}
	}
}

func TestPortfolioProgressEvents(t *testing.T) {
	// alpha holds three tasks on the tree the run finds, the second
	// verified between two to prove. beta has nothing to prove. gamma holds
	// two stale tasks.
	root := stalePortfolio(t, "gamma")
	completeFeature(t, root, "alpha", 3)
	dropRecords(t, root, "alpha", "1", "3")
	completeFeature(t, root, "beta", 1)

	// The events and the commands go to one log.
	var log []string
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
		log = append(log, "command "+args[len(args)-1])
		return shell.Response{Stdout: "ok"}, nil
	})
	clock, _ := counterClock()
	options := PortfolioOptions{
		Now: clock,
		TaskStarted: func(event PortfolioTaskStart) {
			log = append(log, fmt.Sprintf("start %s (%d/%d) task %s (%d/%d)", event.Feature, event.FeatureIndex, event.FeatureTotal, event.TaskID, event.Index, event.Total))
		},
		TaskFinished: func(event PortfolioTaskFinish) {
			log = append(log, fmt.Sprintf("end %s (%d/%d) task %s (%d/%d) passed=%v elapsed=%s", event.Feature, event.FeatureIndex, event.FeatureTotal, event.TaskID, event.Index, event.Total, event.Passed, event.Elapsed))
		},
	}
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, options)
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	requireOutcomes(t, "the run", result, "alpha=proven", "beta=nothing-to-verify", "gamma=proven")
	// The feature has its position among the features of the run, and the
	// task its position among the tasks the run selected in the feature:
	// the task that is skipped takes none. The start of a task comes before
	// its command.
	want := []string{
		"start alpha (1/3) task 1 (1/2)", "command ./alpha/pkg1", "end alpha (1/3) task 1 (1/2) passed=true elapsed=1s",
		"start alpha (1/3) task 3 (2/2)", "command ./alpha/pkg3", "end alpha (1/3) task 3 (2/2) passed=true elapsed=1s",
		"start gamma (3/3) task 1 (1/2)", "command ./gamma/pkg1", "end gamma (3/3) task 1 (1/2) passed=true elapsed=1s",
		"start gamma (3/3) task 2 (2/2)", "command ./gamma/pkg2", "end gamma (3/3) task 2 (2/2) passed=true elapsed=1s",
	}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %q\nwant  %q", log, want)
	}
}
