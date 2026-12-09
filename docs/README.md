# Walden Documentation

Walden proves that your code meets its spec, and shows what is no longer proven when either one changes. It is a deterministic CLI that takes a feature from intention to certified release through reviewed documents, executable proofs, and durable evidence. These pages are the reference for the mechanism, organized by what you are trying to do.

## Learn

- **[Quickstart](quickstart.md)** — one real feature from `repo init` to a releasable verdict, in ten minutes.
- **[The Agentic Flow](agentic.md)** — how most teams actually run Walden: the skill authors, the CLI enforces, you keep the judgment calls.

## Understand

- **[The Spec Lifecycle](lifecycle.md)** — the whole mechanism, end to end: how a feature is born, sealed, chained, executed, proven, and certified. Start here to understand *why* the commands do what they do.
- **[Product Boundaries](boundaries.md)** — what the open-source kernel includes, what belongs to the orchestration layer above it, and where the line is.

## Operate

- **[The Daily Workflow](workflow.md)** — the command loop for authoring, approving, executing, reconciling, and certifying, phase by phase.
- **[Brownfield Adoption](adoption.md)** — bringing a repository with existing specs into the current contract: `walden adopt`, triaging the partition, and retiring superseded eras.
- **[Contract Consolidation](consolidation.md)** — keeping a growing portfolio consistent in small steps: pending contract changes, the bounded review scope, and the approved current-contract view.
- **[CI Integration](ci.md)** — the generated validation workflow, evidence and criterion traces in pull requests, pipeline stages, and gating releases on the certification verdict.
- **[Parallel Branches](branches.md)** — several features in flight at once: what a merge does to evidence and approvals, how to resolve the conflicts it leaves under `.walden/`, and how to avoid most of them.

## Reference

- **[CLI Commands](reference/cli.md)** — every command: synopsis, flags, behavior, exit codes.
- **[JSON Contract](reference/json.md)** — the versioned envelope, per-command result fields, the three evidence surfaces, and the additivity policy.
- **[Spec File Format](reference/spec-format.md)** — the `.walden/` layout, document frontmatter, EARS criteria, the task and proof grammar, and every convention file.

## Project

- **[Roadmap](roadmap.md)** — current release, near-term work, and the enterprise layer.

## Reading paths

- *Evaluating Walden?* [Quickstart](quickstart.md), then [The Agentic Flow](agentic.md), then [The Spec Lifecycle](lifecycle.md).
- *Working with a coding agent?* [The Agentic Flow](agentic.md) — delegate repetitive authoring and CLI operations while retaining human review and approval.
- *Adopting it on an existing repository?* [The Spec Lifecycle](lifecycle.md), then [Brownfield Adoption](adoption.md).
- *Using it every day?* [The Daily Workflow](workflow.md) with [CLI Commands](reference/cli.md) at hand.
- *Running several features or agents in parallel?* [Parallel Branches](branches.md), then [CI Integration](ci.md).
- *Building tooling on top?* [JSON Contract](reference/json.md), then [Spec File Format](reference/spec-format.md).

Documentation describes the released version whose tag matches this checkout. Version history lives in the [CHANGELOG](../CHANGELOG.md); agent-facing operational instructions live in the skill guide ([`skill/walden/SKILL.md`](../skill/walden/SKILL.md)), distributed through the Skills CLI and intentionally self-contained.
