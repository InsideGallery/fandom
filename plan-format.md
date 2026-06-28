# Plan Task Authoring Guide (agent)

This guide defines the `docs/aics/plan.md` task format consumed by `./agent.sh`.

Keep format rules in this file. `docs/aics/plan.md` should only contain the plan content and a short link back to this
guide.

## Required Task Block Format

```md
### <TASK-ID> (<SOURCE-STATUS>): <Short Title>

- WHAT: <Clear implementation scope.>
- WHERE:
  Layer `domain`: <files/modules>
  Layer `repository`: <files/modules>
  Layer `handler`: <files/modules>
  Tests: <files/modules>
  Swagger/docs: <files/modules>
- WHY: <Why this is required / risk if skipped.>
- References: `<doc/path-1>`, `<doc/path-2>`, `<doc/path-3>`.
- Status: TODO.
```

## Status Lifecycle (In-Block)

Status is tracked by the `- Status:` line inside each TODO block (not in heading text).

- `- Status: TODO.` means queued.
- `- Status: TAKEN.` means currently being executed.
- `- Status: DONE.` means completed.
- Optional manual status: `- Status: BLOCKED.`

`agent.sh` transitions status as follows:

1. Finds the first `###` block where `- Status:` is `TODO`.
2. Changes status to `TAKEN` before execution.
3. Runs the agent for that one task block, passing the full plan file as context.
4. Expects the agent to update status to `DONE` when finished.
5. If the agent exits with failure, runner reverts status back to `TODO`.
6. If the agent succeeds but leaves status not `DONE`, runner enforces `DONE`.
7. Stops after completing one task; invoke again to process the next.

## Common Skip Cases

A `###` block is skipped when any of these are true:

- Missing `- Status: ...`.
- `Status` is not exactly `TODO` after trimming spaces and a trailing period.

When the runner finishes immediately, check the startup log line:

```text
Session started — total ### blocks: <n>, pending TODO blocks: <m>, skipped blocks: <k>
```

If `pending TODO blocks` is `0`, check that each task block has `- Status: TODO.` (exact casing, optional trailing period).

## Gap Register Sync

When `docs/aics/gap.md` is used as an input source, every `### ...` gap must have a matching task block in
`docs/aics/plan.md`.

The `plan.md` copy must preserve:

- The same task ID and heading.
- The same `WHAT`, `WHERE`, and `WHY` content.
- Runner metadata: `References` and `Status`.

Use `docs/aics/gap.md` as the evidence register and `docs/aics/plan.md` as the executable queue.

## Authoring Rules

1. Use unique `<TASK-ID>` values (for example: `WA240-VER-03`).
2. Keep exactly one task per `###` block.
3. Keep headings at level `###`. Do not prefix with `TODO` — the status is tracked by the `- Status:` line inside the block.
4. Keep section keys exact: `WHAT`, `WHERE`, `WHY`, `References`, `Status`.
5. Keep `Status` values uppercase: `TODO`, `TAKEN`, `DONE`, `BLOCKED`.
6. In `WHERE`, list exact files/modules expected to change.
7. In `References`, include all source docs required for implementation.
8. Prefer ending `Status` with a trailing period for consistency (`- Status: TODO.`).
9. Do not place runner instructions inside `plan.md`; update this file instead.

## Minimal Example

```md
### WA999-VER-01 (MISSING): Add endpoint parity for sample flow

- WHAT: Add `/v2/sampleapi/items/{id}` read endpoint with legacy-compatible response.
- WHERE:
  Layer `handler`: `services/sampleapi/internal/handler/item.go`, `router.go`.
  Layer `domain`: `services/sampleapi/internal/domain/item/{port,service}.go`.
  Layer `repository`: `services/sampleapi/internal/repository/item.go`.
  Tests: `services/sampleapi/internal/{handler,domain,repository}/item_test.go`.
  Swagger/docs: `services/sampleapi/docs/swagger.json`.
- WHY: Migration parity and consumer cutover are blocked without this route.
- References: `docs/epics/initiative-99/aic.md`, `docs/epics/initiative-99/arc42.md`.
- Status: TODO.
```
