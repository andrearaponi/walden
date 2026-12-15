# Portfolio benchmarks

`internal/benchmarks` provides repeatable Go benchmarks at 50, 100, 250, 400
and 500 features, with and without effective statement links. They use only the
standard library, local Git and disposable data. They neither inspect an existing
portfolio nor execute its proofs. No benchmark uses an absolute CI time limit as
a performance assertion.

## Run

Use the same Go toolchain and machine for comparisons, with no concurrent build,
test or other heavy workload. Record the source commit/tree, any source diff, Go
version, Git version/configuration, OS/architecture, CPU, core count, load and
relevant environment, including `TMPDIR` and its resolved temporary-root path.
Keep that fixture location identical on both sides: path depth affects filesystem
open costs. Keep raw output and exit status; a timeout, skip or failed assertion
is not a sample. Ranges from consecutive repetitions within one process describe
that run only; they do not bound drift between sessions. Alternate whole A/B runs
under the same conditions rather than comparing against an earlier session's table.

```sh
export GOWORK=off GOPROXY=off GOTOOLCHAIN=local GOFLAGS=
go version
git --version
printf 'TMPDIR=%s\n' "${TMPDIR-<unset>}"
(cd "${TMPDIR:-/tmp}" && pwd -P)
git rev-parse HEAD 'HEAD^{tree}'
git status --porcelain

# Focused fixture and measurement-integrity checks.
go test -v -count=1 ./internal/benchmarks

# Judgment only; no proof commands execute.
go test -run '^$' -bench '^BenchmarkPortfolio(Release|AdoptPlan)$' \
  -benchtime=1x -count=5 -timeout=15m ./internal/benchmarks > judgment.log 2>&1
if grep -E -- '--- (FAIL|SKIP)' judgment.log; then exit 1; fi
test "$(grep -c '^BenchmarkPortfolio.* ns/op' judgment.log)" -eq 100

# Actual verification, with separately observed proof-command time.
# This matrix is deliberately more expensive; start with one iteration.
go test -run '^$' -bench '^BenchmarkPortfolioVerifyProofs$' \
  -benchtime=1x -count=1 -timeout=15m ./internal/benchmarks > verification.log 2>&1
if grep -E -- '--- (FAIL|SKIP)' verification.log; then exit 1; fi
test "$(grep -c '^BenchmarkPortfolio.* ns/op' verification.log)" -eq 10
```

Write logs outside the source checkout when source cleanliness matters. Require
both exit zero and all output checks above; run in a fail-fast shell (`set -eu`)
or check every status explicitly. Expected rows equal selected cases × count;
adjust them if selecting a subset. The harness also propagates any benchmark
repetition failure to a nonzero process exit, including failures during cleanup.
This guards Go versions where a failed repetition after the first can otherwise
print `FAIL` inside a run that ends `PASS`, exit zero. Normal tests exercise the
guard with real subprocess repetitions, for assertion and cleanup failures.

To focus on one workload, use, for example,
`-bench '^BenchmarkPortfolioRelease/plain/N400$'`.
Every timed iteration asserts that the expected features and tasks were judged;
verification additionally checks accepted executions and actual proof-call counts.
Normal tests include negative controls rejecting incomplete or incorrect reports.
Git availability is required, not silently skipped. Fixtures and generated
approvals are temporary, committed before timing, and removed by Go test cleanup.
The fixture disables automatic Git maintenance/GC, fsmonitor and untrackedCache
locally before staging/committing, so background Git work cannot overlap timing
or teardown. Caller process-local Git configuration is preserved by the helper.

## Inputs and interpretation

Each synthetic feature has two criteria and two leaves, with one unique `printf`
marker command per leaf. Requirements, design and tasks are approved through the
workflow API, not by manufacturing approval seals. In the linked case, each odd
feature supersedes the first criterion of its even predecessor. Pairs are
independent and acyclic, and each retains three live obligations. For N features:

| Workload | Plain | Linked |
| --- | ---: | ---: |
| Features judged | N | N |
| Superseded leaves | 0 | N/2 |
| Pending leaves in release fixture | 2N | 3N/2 |
| Real commands in verification fixture | 2N | 3N/2 |

Release and adoption use unchecked tasks with no ledger. Release must reject the
portfolio only for pending evidence, with all other criteria passing; adoption
must classify each feature as complete (nothing to adopt). That adoption result
is not a release certificate.

Verification uses a separate synthetic completed-checkbox fixture without a
ledger: the proofs are unrecorded, not represented as historical passes. It calls
the actual `VerifyPortfolio` path with `--all --check` semantics. It executes
commands but does not persist ledgers or alter checkboxes. Unique marker argv
prevent step reuse from turning the proof workload into six commands or a no-op.
No services, sleeps, network or artificial durations are involved.

- `ns/op` includes the whole API invocation and its result assertions, including
  actual Git/process work, but not CLI startup or text/JSON rendering.
- `B/op` and `allocs/op` are allocation metrics, not retained heap size.
- `features/op`, `pending/op` and `superseded/op` report result counts checked
  against the expected fixture workload. Release and adoption report observed
  counts; verification prints the expected feature count after asserting that the
  observed count matches it. Adoption also checks and reports
  superseded leaves, so linked rows cannot silently measure a plain portfolio.
- `proof-calls/op` counts actual proof runner invocations; `proof-ns/op` sums their
  elapsed wall time (including process startup and runner containment). It is
  **already included** in verification `ns/op`, not an extra cost to add. The
  remainder includes judgment, tree captures, execution-integrity checks,
  profile/selection work and assertions; it is not pure link-resolution time.

Synthetic marker proofs intentionally cost less than real project tests. Neither
these fixtures nor a pending-task release benchmark predicts the proof time of a
real portfolio. A single verification matrix is a smoke measurement, not a
stable performance comparison. Repeat both sides at least five times, alternating
A/B runs on the same fixture shape, before claiming a change; report medians, ranges
and the measured limiter. Go fixtures are regenerated with fresh approval times,
so their bytes can differ between repetitions. Only the CLI comparison below
reuses exactly the same committed bytes. Do not compare plain and linked timings
as identical workloads: their effective obligations differ.

## End-to-end comparisons

Measure a compiled CLI separately when reporting user-visible latency. Build both
revisions before timing. Use the same committed disposable Git fixture for both,
time process startup through stdout/stderr collection, then parse outputs outside
the timer. Before staging or committing either fixture, set its repo-local Git
configuration to `maintenance.auto=false`, `gc.auto=0`, `core.fsmonitor=false` and
`core.untrackedCache=false`, just as the Go fixture does. Apply identical settings
to both sides and record them along with `git --version`; do not change global
configuration. Automatic maintenance may otherwise spawn a detached repack that
runs during early samples and races temporary-repository cleanup.
Record binary SHA-256, source commit/tree, toolchain, argv, exit code,
stdout/stderr, output cardinalities and worktree cleanliness. For the shipped
three-leaf demo copied under N distinct feature names, release exits 1 with 3N
pending leaves and only the evidence criterion failing. Do not count that
expected rejection as an execution failure or treat arbitrary exit 1 as valid.

A historical plain-portfolio comparison can copy the three documents from
`examples/todo-app-demo/.walden/specs/todo-app/` into a temporary repository under
400 distinct names and commit them. No proof scripts or ledgers are necessary:
release judges pending work without executing it. Keep those exact fixture bytes
for both binaries. This demo fixture is intentionally distinct from the smaller
two-leaf benchmark fixture; their absolute timings are not interchangeable.

## Profile separately

Profiling perturbs the run; never mix its number into the reported timing samples.
Build the benchmark binary outside the source tree to avoid introducing an
untracked file into the source checkout:

```sh
scratch=$(mktemp -d)
go test -c -o "$scratch/benchmarks.test" ./internal/benchmarks
"$scratch/benchmarks.test" -test.run '^$' \
  -test.bench '^BenchmarkPortfolioRelease/plain/N400$' \
  -test.benchtime=1x -test.cpuprofile "$scratch/cpu.out" \
  -test.memprofile "$scratch/mem.out"
go tool pprof -top -cum "$scratch/benchmarks.test" "$scratch/cpu.out"
go tool pprof -top -alloc_space -cum "$scratch/benchmarks.test" "$scratch/mem.out"
```

The profile includes untimed fixture setup/cleanup too; attribute samples by
stack, not only total duration. Inspect filesystem/syscall versus CPU allocation
cost, actual snapshot/index construction and strict per-input binding separately.
Git invocation counts alone cannot establish one portfolio scan per invocation.
A change must retain verdict/cardinality assertions; a faster early rejection is
not a performance improvement. Preserve useful artifacts outside source history,
and remove your own scratch files when finished.
