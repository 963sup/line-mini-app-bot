---
name: docs-governance
description: Review, write, or consolidate project documentation. Use this skill for drift between specifications and implementation, overlapping ownership, broken navigation, or documentation and standards updates.
---

# Project documentation governance

Start with what the reader needs to accomplish. Inputs can include a question, a set of instructions, a group of pages, or a Git diff. For reviews, deliver findings with evidence. For updates, make the smallest change to the authoritative page and report the verification results.

## References by task

Read the relevant guide when a task requires a specialized method or tool. Resolve relative paths from the guide's directory. Determine scope and authorization from the current task.

| Task                                                                                                                                 | Full workflow and pinned sources                                                                                                                                                                                        |
| ------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Writing, review, STE linting and rewriting, governance, large audits split into batches, agent assignments, and remediation planning | [Technical documentation toolkit](upstream/technical-documentation/guide.md) · [Upstream version](https://github.com/vincentkoc/dotskills/tree/32d5dd47ad097b852be369fddff6749b7db6c07a/skills/technical-documentation) |
| Architecture inventory, conceptual models, failure modes, ADRs, and document templates                                               | [Architecture documentation guide](upstream/document-architecture/guide.md) · [Upstream version](https://github.com/soderlind/skills/tree/ba09e3b76bfd779c218e07365ceff318b5bf6743/skills/document-architecture)        |
| The four Diátaxis document types, reader goals, and outlines                                                                         | [Documentation writing guide](upstream/documentation-writer/guide.md) · [Upstream version](https://github.com/github/awesome-copilot/tree/2824beb742e016ff49afa323849982ffadecbf67/skills/documentation-writer)         |
| Read-only drift scans, severity, counterevidence, coverage gaps, and remediation handoff                                             | [Documentation sync audit guide](upstream/docs-sync-audit/guide.md) · [Upstream version](https://github.com/github/awesome-copilot/tree/2824beb742e016ff49afa323849982ffadecbf67/skills/docs-sync-audit)                |

Run these tools from the repository root to check Simplified Technical English or screen multiple files for drift.

```bash
python3 .agents/skills/docs-governance/upstream/technical-documentation/scripts/ste-lint.py README.md
python3 .agents/skills/docs-governance/upstream/docs-sync-audit/scripts/docs_drift.py --top 30
```

## From question to evidence

1. Use Git to verify the branch, commit, and working tree. Identify whether the task calls for review or edits, who the reader is, the expected outcome, and the most consequential claim. For a repository-wide review, use `git ls-files --cached --others --exclude-standard` to inventory README and AGENTS files, standards, designs, workflows, examples, and configuration. Prioritize content that could lead to incorrect authorization, operational errors, or release failures.
2. Use the [documentation ownership rules](../../../docs/standards/documentation.md#%E6%AC%8A%E5%A8%81%E4%BE%86%E6%BA%90) to identify the authoritative location. Trace use cases and product operations from the [capability matrix](../../../docs/design/model/business_capability_model.md#%E4%B8%83%E8%A6%81%E7%B4%A0%E7%94%A8%E4%BE%8B%E7%9F%A9%E9%99%A3) to their contracts. Trace system responsibilities from the [architecture boundaries](../../../docs/architecture/boundaries.md) to wiring and implementation. For operational guidance, verify the working directory, identity, prerequisites, success criteria, and what to do after failure.
3. Locate relevant material with `rg`, then check it against source code, contracts, wiring, and tests. If cross-module rules or impact remain unclear, use the tracing method in [semantic development](../semantic-development/SKILL.md). Use the [source bundling guide](../repomix-explorer/SKILL.md) for known files only when the task requires a source bundle.
4. Trace each entry point through the decision and commit to the observable result, and look for evidence that could overturn the finding. For example, to determine whether Journal directly depends on other storage adapters, inspect bootstrap wiring, Store fields, and transaction calls. If a scanner reports a missing command, resolve it from the working directory specified in the documentation first. For each finding, record the documentation claim, the source and test locations that confirm or contradict it, and the impact on readers. Distinguish current behavior, proposals, historical behavior, and open questions.

Treat scanner hits as items to verify. If a scanner is unavailable, check in-scope claims, links, and commands directly. Resolve commands and Go packages from the documented directory. Check implementation and deployment settings for dynamic environment variables and standalone CLI entry points. Verify example paths and tool-specific settings in upstream templates in the context where they are used.

## From evidence to acceptance

- **Review.** Rank findings by reader impact and identify the authoritative location to update. Report confirmed findings, ruled-out false positives, and areas that were only inventoried. Record possible implementation defects as product issues and keep hypotheses out of the specification.
- **Writing and consolidation.** Organize content around what the reader needs to do, whether that is learning, completing a task, looking up a value, or understanding why something works. Use project terminology. Record current rules on the authoritative page and link to that section from other entry points. Before removing an old page, follow the current index to each still-relevant topic and search the repository for inbound links, old paths, and anchors. If a page only points readers to a new location, update navigation according to the [document lifecycle](../../../docs/standards/documentation.md#%E7%94%9F%E5%91%BD%E9%80%B1%E6%9C%9F) and use Git to trace historical locations.
- **Verification.** Run `scripts/tooling/node.sh pnpm docs:check` and `git diff --check` from the repository root. For architecture claims, select tests from the [verification workflow](../../../docs/workflows/verification.md#%E5%BE%8C%E7%AB%AF%E6%9E%B6%E6%A7%8B%E6%B8%AC%E8%A9%A6). For contract claims, also check the inventory, handlers, and consumers. Start from the original reader entry point and confirm that readers can find the answer and the next step. If verification fails, correct the corresponding claim.
- **Delivery.** Report the baseline, review scope, key evidence, fixes or recommendations, checks that passed, and items that remain unverified. Use third-party scanners, additional formatting rules, and report files only when they help resolve the current task.
