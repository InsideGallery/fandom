#!/usr/bin/env bash
set -euo pipefail

PLAN="${PLAN:-docs/aics/plan.md}"

CODEX_BIN="${CODEX_BIN:-codex}"
CODEX_EXTRA_ARGS="${CODEX_EXTRA_ARGS:---dangerously-bypass-approvals-and-sandbox}"
CODEX_RETRY_EXIT_101="${CODEX_RETRY_EXIT_101:-2}"
CODEX_RETRY_BACKOFF_SEC="${CODEX_RETRY_BACKOFF_SEC:-2}"
VERIFY_MAX_FIX_ATTEMPTS="${VERIFY_MAX_FIX_ATTEMPTS:-3}"

CLAUDE_BIN="${CLAUDE_BIN:-claude}"
# acceptEdits + an explicit allowedTools list skips all confirmations and,
# unlike --dangerously-skip-permissions, works when claude runs as root inside
# a container (the dangerous flag is rejected with a security error there).
CLAUDE_EXTRA_ARGS="${CLAUDE_EXTRA_ARGS:---permission-mode acceptEdits --allowed-tools Bash Edit Write Read Glob Grep WebFetch WebSearch TodoWrite Task}"

AGENT="${1:-}"
AGENT_BIN=""
AGENT_EXTRA_ARGS=""
AGENT_HELP=""
AGENT_MODE=""
PLAN_REPO_ROOT=""

usage() {
  cat <<USAGE
Usage: $0 <agent>

Agents:
  codex    Run tasks with CODEX_BIN (default: codex)
  claude   Run tasks with CLAUDE_BIN (default: claude)

Environment:
  PLAN                         Plan file path (default: docs/aics/plan.md)
  CODEX_BIN                    Codex executable, for example vcodex
  CODEX_EXTRA_ARGS             Extra Codex args (default: --dangerously-bypass-approvals-and-sandbox)
  CODEX_RETRY_EXIT_101         Codex retry count for exit 101 (default: 2)
  CODEX_RETRY_BACKOFF_SEC      Codex retry delay (default: 2)
  VERIFY_MAX_FIX_ATTEMPTS      Test/lint repair sessions before stopping (default: 3)
  CLAUDE_BIN                   Claude executable
  CLAUDE_EXTRA_ARGS            Extra Claude args (default: --permission-mode acceptEdits --allowed-tools ...)
USAGE
}

log() {
  printf '=== %s — %s ===\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"
}

configure_plan_context() {
  local plan_dir plan_base plan_abs repo_root

  plan_dir=$(dirname "$PLAN")
  plan_base=$(basename "$PLAN")

  if [ ! -d "$plan_dir" ]; then
    log "Plan directory not found: $plan_dir"
    exit 1
  fi

  plan_abs="$(cd "$plan_dir" && pwd -P)/$plan_base"
  if [ ! -f "$plan_abs" ]; then
    log "Plan file not found: $plan_abs"
    exit 1
  fi

  if repo_root=$(git -C "$(dirname "$plan_abs")" rev-parse --show-toplevel 2>/dev/null); then
    PLAN_REPO_ROOT="$repo_root"
  else
    PLAN_REPO_ROOT="$(pwd -P)"
  fi

  PLAN="$plan_abs"
  cd "$PLAN_REPO_ROOT"

  log "Using plan=$PLAN"
  log "Using repository root=$PLAN_REPO_ROOT"
}

split_extra_args() {
  local raw="$1"
  local -n out_ref="$2"

  out_ref=()

  if [ -n "$raw" ]; then
    # shellcheck disable=SC2206
    out_ref=($raw)
  fi
}

supports_flag() {
  local flag="$1"

  # Match the flag only at flag-char boundaries so e.g. "--prompt" does NOT
  # match the unrelated flag "--prompt-suggestions" present in newer claude.
  printf '%s' "$AGENT_HELP" | grep -qE -- "(^|[^A-Za-z0-9_-])${flag}([^A-Za-z0-9_-]|$)"
}

configure_agent() {
  case "$AGENT" in
    codex)
      AGENT_BIN="$CODEX_BIN"
      AGENT_EXTRA_ARGS="$CODEX_EXTRA_ARGS"
      ;;
    claude)
      AGENT_BIN="$CLAUDE_BIN"
      AGENT_EXTRA_ARGS="$CLAUDE_EXTRA_ARGS"
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    "")
      usage >&2
      exit 2
      ;;
    *)
      printf 'Unknown agent: %s\n\n' "$AGENT" >&2
      usage >&2
      exit 2
      ;;
  esac

  if ! command -v "$AGENT_BIN" >/dev/null 2>&1; then
    log "Agent binary not found: $AGENT_BIN"
    log "Set ${AGENT^^}_BIN to the executable name or path."
    exit 1
  fi

  if [ "$AGENT" = "codex" ] && "$AGENT_BIN" exec --help >/dev/null 2>&1; then
    AGENT_MODE="codex-exec"
    AGENT_HELP=$("$AGENT_BIN" exec --help 2>&1 || true)
  else
    AGENT_MODE="$AGENT"
    AGENT_HELP=$("$AGENT_BIN" --help 2>&1 || true)
  fi

  log "Using agent=$AGENT bin=$AGENT_BIN mode=$AGENT_MODE"
}

run_agent() {
  local prompt="$1"
  local task_label="${2:-unknown}"
  local -a cmd extra_args
  local max_attempts attempt rc

  split_extra_args "$AGENT_EXTRA_ARGS" extra_args

  cmd=("$AGENT_BIN")

  if [ "$AGENT_MODE" = "codex-exec" ]; then
    cmd+=("exec")
  fi

  if [ ${#extra_args[@]} -gt 0 ]; then
    cmd+=("${extra_args[@]}")
  fi

  case "$AGENT" in
    codex)
      if supports_flag "--prompt"; then
        cmd+=("--prompt" "$prompt")
      else
        cmd+=("$prompt")
      fi

      max_attempts=$(( CODEX_RETRY_EXIT_101 + 1 ))
      ;;
    claude)
      if supports_flag "--print"; then
        cmd+=("--print" "$prompt")
      elif supports_flag "-p"; then
        cmd+=("-p" "$prompt")
      elif supports_flag "--prompt"; then
        cmd+=("--prompt" "$prompt")
      else
        cmd+=("$prompt")
      fi

      max_attempts=1
      ;;
  esac

  log "Running $AGENT for: ${task_label:0:80}"

  attempt=1
  while true; do
    set +e
    "${cmd[@]}"
    rc=$?
    set -e

    if [ "$AGENT" = "codex" ] && [ "$rc" -eq 101 ] && [ "$attempt" -lt "$max_attempts" ]; then
      log "Codex exited with code 101 on attempt $attempt/$max_attempts; retrying in ${CODEX_RETRY_BACKOFF_SEC}s"
      attempt=$(( attempt + 1 ))
      sleep "$CODEX_RETRY_BACKOFF_SEC"
      continue
    fi

    break
  done

  if [ "$rc" -ne 0 ]; then
    log "$AGENT exited with code $rc"
  fi

  return "$rc"
}

repo_state_snapshot() {
  git rev-parse --verify HEAD 2>/dev/null || printf 'NO_HEAD\n'
  { git diff --binary --no-ext-diff 2>/dev/null || true; } | git hash-object --stdin
  { git diff --cached --binary --no-ext-diff 2>/dev/null || true; } | git hash-object --stdin
  git status --porcelain=v1 --untracked-files=all 2>/dev/null || true
}

run_agent_expect_changes() {
  local prompt="$1"
  local task_label="$2"
  local before_state after_state rc

  before_state=$(repo_state_snapshot)

  set +e
  run_agent "$prompt" "$task_label"
  rc=$?
  set -e

  if [ "$rc" -ne 0 ]; then
    return "$rc"
  fi

  after_state=$(repo_state_snapshot)
  if [ "$before_state" = "$after_state" ]; then
    log "$AGENT reported success for '$task_label' but made no repository changes"
    return 3
  fi

  return 0
}

# --- plan.md task-block helpers ---
# Task boundaries are `###` headings. A block is eligible when it contains `- Status: TODO`.
count_todo_tasks() {
  awk 'BEGIN { total = 0 } /^### / { total++ } END { print total }' "$PLAN" 2>/dev/null || echo 0
}

count_pending_tasks() {
  awk '
    BEGIN { in_task = 0; task_status = ""; total = 0 }

    function commit_task() {
      if (!in_task) {
        return
      }

      if (toupper(task_status) == "TODO") {
        total++
      }
    }

    /^### / {
      commit_task()
      in_task = 1
      task_status = ""
      next
    }

    in_task && /^- Status:[[:space:]]*/ {
      line = $0
      sub(/^- Status:[[:space:]]*/, "", line)
      sub(/[[:space:]]*\.$/, "", line)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
      task_status = toupper(line)
    }

    END {
      commit_task()
      print total
    }
  ' "$PLAN" 2>/dev/null || echo 0
}

find_next_pending_task() {
  awk '
    BEGIN { in_task = 0; task_status = ""; found = 0 }

    function emit_task(next_start,   end_line) {
      if (!in_task || found) {
        return
      }

      if (toupper(task_status) == "TODO") {
        end_line = next_start - 1
        if (end_line < start_line) {
          end_line = start_line
        }
        print task_id "\t" start_line "\t" end_line "\t" task_header
        found = 1
      }
    }

    /^### / {
      emit_task(NR)
      if (found) {
        exit
      }

      in_task = 1
      task_status = ""
      task_id = $2
      start_line = NR
      task_header = $0
      next
    }

    in_task && /^- Status:[[:space:]]*/ {
      line = $0
      sub(/^- Status:[[:space:]]*/, "", line)
      sub(/[[:space:]]*\.$/, "", line)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
      task_status = toupper(line)
    }

    END {
      emit_task(NR + 1)
    }
  ' "$PLAN" 2>/dev/null
}

update_task_status() {
  local task_id="$1"
  local to_status="$2"
  local tmp

  tmp=$(mktemp /tmp/agent-plan-XXXXXX)

  if ! awk -v task_id="$task_id" -v to_status="$to_status" '
    BEGIN { in_target = 0; changed = 0 }

    /^### / {
      in_target = ($0 ~ "^###[[:space:]]+" task_id "([[:space:]]|$)")
    }

    in_target && /^- Status:[[:space:]]*/ {
      $0 = "- Status: " to_status "."
      changed = 1
      in_target = 0
    }

    {
      print
    }

    END {
      if (!changed) {
        exit 2
      }
    }
  ' "$PLAN" > "$tmp"; then
    rm -f "$tmp"
    return 1
  fi

  mv "$tmp" "$PLAN"
}

_PENDING_TASK_ID=""

_revert_pending_task() {
  if [ -n "$_PENDING_TASK_ID" ]; then
    log "Interrupted — reverting $_PENDING_TASK_ID to TODO"
    update_task_status "$_PENDING_TASK_ID" "TODO" || true
    _PENDING_TASK_ID=""
  fi
}

get_task_status() {
  local task_id="$1"

  awk -v task_id="$task_id" '
    BEGIN { in_target = 0 }

    /^### / {
      if (in_target) {
        exit
      }
      in_target = ($0 ~ "^###[[:space:]]+" task_id "([[:space:]]|$)")
    }

    in_target && /^- Status:[[:space:]]*/ {
      line = $0
      sub(/^- Status:[[:space:]]*/, "", line)
      sub(/[[:space:]]*\.$/, "", line)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
      print toupper(line)
      exit
    }
  ' "$PLAN" 2>/dev/null
}

extract_task_block() {
  local start_line="$1"
  local end_line="$2"

  sed -n "${start_line},${end_line}p" "$PLAN"
}

do_plan_task() {
  local next_task task_id start_line end_line task_header task_name task_block plan_content prompt rc status_after

  next_task=$(find_next_pending_task)
  [ -n "$next_task" ] || return 1

  IFS=$'\t' read -r task_id start_line end_line task_header <<< "$next_task"
  task_name=$(printf '%s\n' "$task_header" | sed -E 's/^### TODO[[:space:]]+//')

  log "Plan task found: $task_header"

  if ! update_task_status "$task_id" "TAKEN"; then
    log "Failed to mark task status as TAKEN: $task_id"
    return 1
  fi

  _PENDING_TASK_ID="$task_id"
  trap '_revert_pending_task; exit 130' INT TERM

  task_block=$(extract_task_block "$start_line" "$end_line")
  plan_content=$(cat "$PLAN")

  prompt=$(cat <<PROMPT
Read and execute exactly one task from $PLAN.

Full plan file (for context — understand the overall scope and all other tasks before starting):
$plan_content

Task to implement in this session:
- Task ID: $task_id
- Block lines in plan: $start_line-$end_line
- Repository root: $PLAN_REPO_ROOT

Task block:
$task_block

Execution requirements:
1. Implement ONLY the task with ID $task_id using its WHAT, WHERE, WHY, and References.
2. Implement the task exactly as written, including intentional breaking contract changes when the task says so.
3. Work from the repository root above. Do not run build, test, lint, format, or Git commands from the MetricAid workspace root.
4. Work autonomously; do not wait for interactive approval before running commands or editing files.
5. Run relevant tests/lint for touched areas within the repository root above and summarize validation.
6. When fully done, update ONLY this task's status line in $PLAN:
   - Status: TAKEN.
   to
   - Status: DONE.
7. Do not modify the status of any other task.
8. Commit ONLY this task's changes and its $PLAN status update. Do not include unrelated pre-existing worktree changes.
9. The commit message must include #AI-assisted and a concise summary of what was done.
10. Do not push.
PROMPT
)

  set +e
  run_agent "$prompt" "plan: $task_name"
  rc=$?
  set -e

  trap - INT TERM
  _PENDING_TASK_ID=""

  if [ "$rc" -ne 0 ]; then
    log "Task failed, reverting status TAKEN -> TODO for $task_id"
    if ! update_task_status "$task_id" "TODO"; then
      log "Failed to revert task status for $task_id"
    fi

    return "$rc"
  fi

  status_after=$(get_task_status "$task_id")
  if [ "$status_after" != "DONE" ]; then
    log "Task status after $AGENT is '$status_after'; runner will enforce DONE for $task_id"
    if ! update_task_status "$task_id" "DONE"; then
      log "Task completed but failed to mark status DONE: $task_id"
      return 1
    fi
  fi

  log "Task marked DONE: $task_id"
}

do_verify() {
  local lint_output lint_output_tail lint_prompt lint_rc repair_rc test_output test_output_tail test_prompt test_rc

  log "Running tests in $PLAN_REPO_ROOT..."
  test_output=$(mktemp /tmp/agent-test-output-XXXXXX)
  set +e
  make test 2>&1 | tee "$test_output"
  test_rc=${PIPESTATUS[0]}
  set -e

  if [ "$test_rc" -ne 0 ]; then
    log "Tests FAILED — asking $AGENT to fix"
    test_output_tail=$(tail -n 240 "$test_output")
    rm -f "$test_output"

    test_prompt=$(cat <<PROMPT
The runner already executed 'make test' from $PLAN_REPO_ROOT and it failed. Fix the failures below.

Latest test output, last 240 lines:
$test_output_tail

Requirements:
1. Inspect the failing packages and files before rerunning the full command.
2. Edit the code to fix the failures; do not stop after only reproducing the failure.
3. Rerun targeted tests, then rerun 'make test' when practical.
4. Do not run build, test, lint, format, or Git commands from the MetricAid workspace root.
5. Commit only the verification-fix changes you made, with a commit message that includes #AI-assisted and a concise
   summary of what was done. Do not include unrelated pre-existing worktree changes. Do not push.
6. Follow all architecture rules from AGENTS.md and any repository agent instructions.
7. If you cannot make a repository change that plausibly fixes the output, exit non-zero and explain why.

Output what you fixed.
PROMPT
)

    set +e
    run_agent_expect_changes "$test_prompt" "fix: test failures"
    repair_rc=$?
    set -e

    if [ "$repair_rc" -eq 3 ]; then
      return 3
    fi

    if [ "$repair_rc" -ne 0 ]; then
      log "$AGENT failed while fixing test failures"
      return 2
    fi

    return 1
  fi
  rm -f "$test_output"
  log "Tests passed"

  log "Running linter in $PLAN_REPO_ROOT..."
  lint_output=$(mktemp /tmp/agent-lint-output-XXXXXX)
  set +e
  make lint 2>&1 | tee "$lint_output"
  lint_rc=${PIPESTATUS[0]}
  set -e

  if [ "$lint_rc" -ne 0 ]; then
    log "Lint FAILED — asking $AGENT to fix"
    lint_output_tail=$(tail -n 240 "$lint_output")
    rm -f "$lint_output"

    lint_prompt=$(cat <<PROMPT
The runner already executed 'make lint' from $PLAN_REPO_ROOT and it failed. Fix every lint issue below.

Latest lint output, last 240 lines:
$lint_output_tail

Requirements:
1. Inspect the files named in the lint output before rerunning the full command.
2. Edit the code to fix the lint issues; do not stop after only reproducing the failure.
3. Rerun targeted lint checks, then rerun 'make lint' when practical.
4. Do not run build, test, lint, format, or Git commands from the MetricAid workspace root.
5. Commit only the verification-fix changes you made, with a commit message that includes #AI-assisted and a concise
   summary of what was done. Do not include unrelated pre-existing worktree changes. Do not push.
6. Follow all architecture rules from AGENTS.md and any repository agent instructions.
7. If you cannot make a repository change that plausibly fixes the output, exit non-zero and explain why.

Output what you fixed.
PROMPT
)

    set +e
    run_agent_expect_changes "$lint_prompt" "fix: lint errors"
    repair_rc=$?
    set -e

    if [ "$repair_rc" -eq 3 ]; then
      return 3
    fi

    if [ "$repair_rc" -ne 0 ]; then
      log "$AGENT failed while fixing lint errors"
      return 2
    fi
    return 1
  fi
  rm -f "$lint_output"
  log "Lint passed"

  return 0
}

configure_agent
configure_plan_context

total_todo=$(count_todo_tasks)
pending_todo=$(count_pending_tasks)
non_pending_todo=$(( total_todo - pending_todo ))

log "Session started — agent=$AGENT total TODO blocks: $total_todo, pending TODO blocks: $pending_todo, skipped blocks: $non_pending_todo"

if [ -z "$(find_next_pending_task)" ]; then
  log "No pending TODO blocks in $PLAN"
  exit 0
fi

log "Phase 1: executing one plan.md task"
if ! do_plan_task; then
  log "Task execution failed. Stopping."
  exit 1
fi

log "Phase 2: verification"

verify_fix_attempts=0
while true; do
  set +e
  do_verify
  verify_rc=$?
  set -e

  case "$verify_rc" in
    0)
      log "ALL DONE — task complete, tests pass, lint clean. Stopping."
      exit 0
      ;;
    1)
      verify_fix_attempts=$(( verify_fix_attempts + 1 ))

      if [ "$verify_fix_attempts" -ge "$VERIFY_MAX_FIX_ATTEMPTS" ]; then
        log "Verification still failing after $verify_fix_attempts fix attempts. Stopping."
        exit 1
      fi

      log "Verification had failures — fix attempt $verify_fix_attempts/$VERIFY_MAX_FIX_ATTEMPTS complete; re-checking"
      sleep 1
      ;;
    *)
      if [ "$verify_rc" -eq 3 ]; then
        log "Verification repair made no repository changes. Stopping to avoid repeating the same failure."
        exit 1
      fi

      log "Verification failed due to $AGENT runner error (exit $verify_rc). Stopping."
      exit "$verify_rc"
      ;;
  esac
done
