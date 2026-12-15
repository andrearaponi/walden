# CI Integration

Walden's commands are deterministic, exit-code honest, and split cleanly between producing evidence and judging it — which makes the CI story three small recipes rather than a framework.

## Spec validation on every PR

`walden repo init` generates `.github/workflows/validate-walden.yml`, pinned to the CLI version that generated it (`go install …/cmd/walden@vX.Y.Z`). It runs `walden validate <feature> --all --json` for every feature whenever `.walden/**` changes — structural validation, traceability, freshness — so a PR cannot merge a broken or stale spec chain unnoticed. It also fails on an evidence ledger that cannot be read, such as one a merge left with conflict markers.

The workflow is ordinary generated code: review it, commit it, adjust triggers to taste. Running `walden repo init` again after a CLI upgrade refreshes the pin and keeps your adjustments: it replaces the version in the install step and nothing else. To regenerate the workflow from the current template, delete it and run `walden repo init` again.

The workflow runs the release its pin names. A check that a later release adds to `walden validate` reaches your CI when the pin is refreshed.

## Evidence in pipelines: produce and judge

The division of labor — [invariant #2](lifecycle.md#the-invariants) — maps directly onto pipeline stages:

**Produce** (executes proofs, writes the ledger):

```bash
walden verify --check    # report-only: re-proves every feature, writes nothing — the PR gate
walden verify            # persisting: refreshes evidence — the merge/main job
```

Without a feature name the run goes through every feature in name order and binds every record to one code identity, captured before the first proof; name a feature to prove that one alone. `--check` answers whether the selected proofs satisfy verification policy without persisting the ledger. It does not prevent command side effects or sandbox the proof. Mutation or an unavailable required identity rejects verification: a run without a feature name then starts no further proof and exits `1`, as it does when a feature is failed, blocked or not run, and a run with a feature name contaminates its later executions. The persisting form belongs where its output can be committed — evidence documents are shared repository state, reviewed like the specs they prove, so a main-branch job that runs `verify` should commit the refreshed ledger (a dirty `.walden/` legitimately precedes its own commit and only warns at the gate; it blocks under `--strict`).

Machines that run proofs should declare [environment probes](reference/spec-format.md#environmentmd): every record then carries the toolchain versions that produced it, and a later failure on a different machine diagnoses itself (`environment drift: go: recorded "go1.25.0" → current "go1.24.0"`).

**Judge** (reads everything, writes nothing):

```bash
walden release check --json
```

Gate the release pipeline on its exit code and retain the scope, assurance gaps, `completion`, and `certified_commit`. A selected-feature verdict is not a whole-repository claim. Reproducibility of spec/evidence inputs is attested only when strict committed-input binding succeeds; default mode can judge local metadata.

## Rehearse a named release check on a clean checkout

Use a fresh checkout of the exact candidate commit. Keep builds, logs and redirected output outside it. Check `git status --porcelain --untracked-files=all --ignored` before running proofs and again before judging the result. Stop on unexpected paths; don't hide them with ignore rules.

An untracked, non-ignored file outside `.walden/` counts even if no proof reads it. With the file present, proofs can pass but `release check` blocks on the path. In a clean checkout of the same commit, those records now describe a different tree: regression tasks can be `stale-code` even with a committed ledger.

For a single feature, review the proof commands and environment probes, then run `walden verify <feature>` after the last change on the clean candidate. Inspect `walden evidence status <feature>` for unexpected inputs, then run `walden release check <feature> --json`. If the project keeps metadata private, report that local scope. For strict certification, the judged inputs must be in the commit: repeat the gate with `--strict` on a clean checkout of that commit, without refreshing the ledger in between.

## Evidence and trace in pull requests

The generated `validate-walden.yml` workflow checks that specifications are well-formed and fresh, not which criteria are proven. To show reviewers what a pull request promises and what actually passed, publish `walden release check` and `walden trace --markdown` to the job summary and, optionally, to a single updating PR comment.

The workflow below scopes itself to features touched under `.walden/specs/` or `.walden/evidence/` by the pull request, so it stays fast and readable even in repositories with hundreds of specifications. It uses only `walden` and the preinstalled GitHub CLI (`gh`) — no third-party actions.

```yaml
name: Walden PR Evidence

on:
  pull_request:

permissions:
  contents: read
  pull-requests: write

jobs:
  evidence:
    runs-on: ubuntu-latest
    steps:
      - name: Check out repository
        uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version: "1.25"

      - name: Install walden
        run: go install github.com/andrearaponi/walden/cmd/walden@v0.20.0 # pin the release you use

      - name: Verify touched features and build PR report
        id: evidence
        run: |
          set -euo pipefail
          features=$(git diff --name-only "origin/${GITHUB_BASE_REF}...HEAD" -- .walden/specs/ .walden/evidence/ \
            | awk -F/ '$2 == "specs" && NF >= 3 { print $3 } $2 == "evidence" && NF >= 3 { sub(/\.json$/, "", $3); print $3 }' \
            | sort -u)

          # Keep temporary reports outside the working tree so release check
          # never sees an untracked file under the Walden root.
          report="${RUNNER_TEMP}/walden-pr-report.md"
          : > "$report"
          printf '<!-- walden:pr-evidence -->\n## Walden Evidence\n\n' >> "$report"

          rc=0
          count=0
          for feature in $features; do
            [ -d ".walden/specs/$feature" ] || continue
            count=$((count + 1))

            verify_rc=0
            walden verify "$feature" || verify_rc=$?
            if [ "$verify_rc" -ne 0 ]; then
              rc=1
            fi

            verdict_rc=0
            verdict=$(walden release check "$feature" 2>&1) || verdict_rc=$?
            if [ "$verdict_rc" -ne 0 ]; then
              rc=1
            fi
            summary=$(printf '%s\n' "$verdict" | head -n 1)

            trace_rc=0
            trace_md=$(walden trace "$feature" --markdown 2>&1) || trace_rc=$?
            if [ "$trace_rc" -ne 0 ]; then
              rc=1
            fi

            {
              printf '### `%s`\n\n' "$feature"
              printf '**%s**\n\n' "$summary"
              printf '%s\n\n' "$trace_md"
              printf '<details>\n<summary>Release check details</summary>\n\n```text\n%s\n```\n\n</details>\n\n' "$verdict"
            } >> "$report"
          done

          if [ "$count" -eq 0 ]; then
            echo "No Walden specifications touched by this pull request." >> "$GITHUB_STEP_SUMMARY"
            echo "has_report=false" >> "$GITHUB_OUTPUT"
            exit 0
          fi

          cat "$report" >> "$GITHUB_STEP_SUMMARY"
          echo "has_report=true" >> "$GITHUB_OUTPUT"
          exit "$rc"

      - name: Post or update PR comment
        if: >-
          always() &&
          github.event_name == 'pull_request' &&
          github.event.pull_request.head.repo.full_name == github.repository &&
          steps.evidence.outputs.has_report == 'true'
        env:
          GH_TOKEN: ${{ github.token }}
          PR_NUMBER: ${{ github.event.pull_request.number }}
          RUN_URL: ${{ github.server_url }}/${{ github.repository }}/actions/runs/${{ github.run_id }}
        run: |
          set -euo pipefail
          report="${RUNNER_TEMP}/walden-pr-report.md"
          body="$report"

          # GitHub PR comments are capped at 65,536 characters; fall back to a
          # pointer to the job summary (1 MiB limit) when a PR touches many specs.
          if [ "$(wc -c < "$report")" -gt 60000 ]; then
            body="${RUNNER_TEMP}/walden-pr-comment.md"
            {
              printf '<!-- walden:pr-evidence -->\n## Walden Evidence\n\n'
              grep -E '^(### `|\*\*Summary: )' "$report"
              printf '\nFull criterion trace tables are in the [workflow job summary](%s).\n' "$RUN_URL"
            } > "$body"
          fi

          comment_id=$(gh api "repos/${GITHUB_REPOSITORY}/issues/${PR_NUMBER}/comments" --paginate \
            --jq '.[] | select(.body | contains("<!-- walden:pr-evidence -->")) | .id' \
            | head -n 1 || true)

          if [ -n "$comment_id" ]; then
            gh api -X PATCH "repos/${GITHUB_REPOSITORY}/issues/comments/${comment_id}" -F "body=@${body}" >/dev/null
          else
            gh pr comment "$PR_NUMBER" --body-file "$body"
          fi
```

Four details matter in practice:

- **Why `walden verify "$feature"` instead of `--check` here.** `walden trace` and `walden release check` read ledgers from disk, while `--check` writes nothing. Running `walden verify "$feature"` inside the ephemeral CI workspace proves the feature on the PR merge commit and updates the runner's local ledger without pushing anything back to the repository. `walden release check "$feature"` (without `--strict`) then certifies the clean code tree and lists the runner-updated ledger as a non-blocking warning.
- **Read-only variant (committed ledgers only).** If your team commits refreshed ledgers with the code and wants CI to judge without executing proofs, drop the `walden verify "$feature"` call, add `--strict` to `walden release check "$feature" --strict`, and check out `ref: ${{ github.event.pull_request.head.sha }}` — otherwise GitHub's synthetic merge commit moves the code identity whenever the base branch advances, turning committed ledgers `stale-code`.
- **Fork pull requests.** `$GITHUB_STEP_SUMMARY` always renders without write permissions. The PR comment step is guarded to same-repository branches because fork pull requests receive a read-only `GITHUB_TOKEN`.
- **Small portfolios.** To report every feature on every PR instead of only touched ones, replace the `git diff` pipeline with `for dir in .walden/specs/*/; do [ -d "$dir" ] && basename "$dir"; done`.

## The release job

```bash
walden verify <feature>                  # refresh the explicitly reviewed scope
# Review and commit its evidence when authorized and permitted by project policy.
walden release check <feature> --strict --json  # exact committed-input judgment
```

Policy knobs, all recorded, none silent:

- **Pending work blocks by default.** A deliberate partial release is an explicit waiver — `--allow-pending --reason "<text>"` — and the reason plus waived task identifiers land in the archived verdict. Treat a waiver in CI as a decision that belongs to a human: pass it from a manually-set variable, never hardcode it into the pipeline.
- **`--strict`** compares the actual consumed spec/evidence bytes and presence against one captured commit, independently of ignore rules. A pending waiver cannot bypass missing inputs or legacy assurance.
- **No bypass exists** for uncommitted code outside `.walden/`, and a repository without usable git fails closed: certification requires a git-backed code identity.

## Parsing output

Every command takes `--json` and emits the [versioned envelope](reference/json.md) on success and error paths alike — parse `result` fields by name, gate on the process exit code, and treat unknown fields as future additions. If you parse `consolidate --json`, account for the [v0.19.0 move of linked statements](reference/json.md#migrating-linked-statements): it broke inline readers without changing `schema_version: v0beta1`. Warnings supplement failed outcomes; do not drop them. Known purity violations reject verification, with assertion and execution-policy facts distinguished. Handle `unattested` and unknown future assurance/state values fail-closed. Use probe-free `adopt <feature>` planning and reviewed current-contract scope before applying legacy migrations; a tool upgrade must not trigger an automatic historical replay.
