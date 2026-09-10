# atlas-tray

## Project Overview

A Windows desktop application that manages and launches multiple MapleStory installations from a system tray icon. Go is the primary language; TypeScript/React is used only for the Wails-hosted UI. There is no database, no HTTP API, and no multi-tenancy — state is a single JSON config file on the user's disk.

The stack is Go 1.24 + Wails v3 (alpha) for the shell and bindings, React + TypeScript + Tailwind + shadcn/ui for the frontend. The canonical requirements live in GitHub issue #1.

Layout (Go packages at repo root): `config` (JSON persistence), `launcher` (process launching), `tray` (system tray), `icons` (executable icon extraction), `validation` (input validation), with `app.go` holding the Wails-bound methods and `frontend/` holding the UI.

## Platform Reality

The application targets **Windows only**, but development happens on WSL/Linux. This asymmetry is the project's most persistent source of breakage — the first implementation attempt burned six consecutive commits on system tray panics.

- Windows-specific code belongs behind `_windows.go` / `//go:build windows` files with a non-Windows stub alongside. Never let a win32 call leak into a file that Linux compiles.
- Tests that touch tray or win32 behavior are Windows-tagged. Passing tests on WSL does not mean the Windows build is healthy.
- CI builds and tests on `windows-latest`; lint and format run on `ubuntu-latest`. Green CI means "compiles and unit tests pass" — it does not mean the tray icon renders or the app launches.
- Anything touching tray icons, window state, or process launching needs a manual Windows check before it can be called done.

## Build & Verification

```bash
go test -tags=dev ./... -count=1   # tests (CI runs these per-package, sequentially)
go build ./...                     # compile check
task build                         # full build via Taskfile
wails3 dev                         # hot-reload development
wails3 generate bindings           # regenerate frontend/wailsjs after changing bound methods
```

The `-tags=dev` flag matters: `assets.go` / `assets_dev.go` and `build_dev.go` / `build_production.go` are build-tag pairs, and the default (production) tags expect embedded frontend assets that only exist after a frontend build. Always run tests with actual command output in hand before reporting completion.

After changing any method bound to the frontend, regenerate bindings — a stale `frontend/bindings/github.com/Chronicle20/atlas-tray/` is a silent failure that only surfaces at runtime.

The frontend has no test runner. `npm run build` (which runs `tsc` first) is the only frontend verification available; treat a type error as a test failure.

## Workflow Rules

When asked to understand or plan something, DO NOT start implementing code changes. Wait for explicit approval before making any edits. Planning and implementation are separate phases.

## Development Workflow

The canonical flow for any non-trivial change is four phases. **`/spec-task` creates a dedicated worktree at `.worktrees/task-NNN-slug/` on a `task-NNN-slug` branch; all subsequent phases run inside that worktree** so docs, code, and the eventual PR are one unit. Each phase is a separate slash command, invoked from a fresh (`/clear`'d) session so the next phase consumes only the prior phase's documented artifacts:

1. `/spec-task <idea>` — run from the main repo. Interactive PRD interview that creates the worktree + branch and commits the PRD. Output: `<worktree>/docs/tasks/task-NNN-slug/prd.md`.
2. `/clear`, then `/design-task <task-id>` — the command cds into the worktree itself; invokes `superpowers:brainstorming`. Output: `design.md` (committed on the task branch).
3. `/clear`, then `/plan-task <task-id>` — invokes `superpowers:writing-plans`. Output: `plan.md` + `context.md` (committed).
4. `/clear`, then `/execute-task <task-id>` — invokes `superpowers:subagent-driven-development`. Reuses the existing worktree; never creates a new one.

Phase commands accept fuzzy task identifiers: `task-012-slug`, `task-012`, `012`, or `12` all resolve to the same folder. They search both `docs/tasks/` (main) and `.worktrees/*/docs/tasks/` to locate the task.

Skip `/spec-task` only for trivial fixes that don't warrant a PRD; document those directly via a brainstorming session.

### Artifact Location Override

Both `superpowers:brainstorming` and `superpowers:writing-plans` default to `docs/superpowers/specs/` and `docs/superpowers/plans/`. **In this project, both go under `docs/tasks/task-NNN-slug/` instead.** When invoking those skills directly (outside the phase commands), pass the task folder explicitly so artifacts land in the right place.

### Implementation Pattern

Implementation work is dispatched to the `task-implementer` agent — never a
bare `general-purpose` subagent. It carries the contracts this repo has paid
for: the `-tags=dev` requirement, per-package `-race` runs, the `pkg-config`
and `wails3` environment traps, a 120-call budget with a PARTIAL hand-back, the
measurement rules for claiming a test is discriminating, and this codebase's
characteristic defect class (a swallowed error surviving as a plausible zero
value that something later writes to disk).

### Code Review Pattern

Code review uses three modular reviewer agents, dispatched in parallel:

- `plan-adherence-reviewer` — verifies plan tasks were actually implemented
- `backend-guidelines-reviewer` — Go checklist (when Go files changed)
- `frontend-guidelines-reviewer` — TS/React checklist (when TS files changed)

Invoke via `superpowers:requesting-code-review` (it dispatches the appropriate subset), or invoke an individual agent directly for ad-hoc checks. Each agent writes its findings to `docs/tasks/task-NNN-slug/audit.md`.

## Design/Plan Output Style

- When producing design.md or plan.md documents, write the full document directly to the file. Do NOT walk through sections interactively or ask for per-section approval. The user will read the committed file.

## Worktree Discipline

- Tasks live in git worktrees (siblings of the main repo under `.worktrees/`). Before planning/designing/executing a task, verify cwd is the correct worktree; if not, `cd` there yourself and continue — do not stop and ask the user to re-run the command. Subagents work inside that same worktree.
- When searching for task PRDs/plans/designs, search across all worktrees (`git worktree list`) before concluding a file is missing.
- Never edit files in the main repo when a task worktree exists for that work.

## Code Review Before PR

- Always run the code-review step before opening a PR. Do not skip even when the task plan looks complete.

## Verification Over Memory

- Wails v3 is pre-1.0 and its API changes between alpha releases. Verify tray, window, and application APIs against the vendored module source or the version's own docs rather than citing them from memory — most of the historical churn in this repo came from calling an API shape that no longer existed.
- For the config file schema, bound method signatures, and validation rules, read the source rather than speculating.

## Context & Cost Guards

This repo opts in to the guards in `~/.claude/hooks/` via `.claude/guards.json`. They are enforced by hooks, not by honor system — several will refuse a tool call outright. Full reference: `~/.claude/hooks/README.md`.

- **Hand off past ~150k context.** The controller never carries a session past ~60 tool calls (≈150k tokens) into a *new* unit of work — unconditionally, no carve-out for tasks remaining. Write the diagnosis into `docs/tasks/task-NNN-slug/`, then have the user `/clear` and re-run the phase command; it resumes from the committed artifacts. Finishing the unit in flight (reviewers, verifiers, doc agents) is still allowed.
- **Subagents stop at 120 tool calls.** Commit what works and report PARTIAL with what is done file by file, what remains, and the exact next step. PARTIAL at the cap is the contracted outcome, not a failure — the controller dispatches a continuation with fresh context.
- **Brief a fresh agent; do not fork.** A fork re-reads this entire conversation on every turn. Dispatch a named agent type with an explicit brief instead; when sharding a review, give each child the artifact path plus its own scope.
- **Never spend a turn waiting.** No `sleep`, no `ps aux`/`pgrep` polling, no re-reading a log until it changes. Use `run_in_background: true` and let the completion notify you, or `Monitor` with an `until` loop and an explicit timeout.
- **No absolute home paths under `docs/`.** Write repo-relative paths.

Each of these has a one-line escape hatch when the exception is real: `CONTEXT-JUSTIFIED:`, `FORK-JUSTIFIED:`, or `POLL-JUSTIFIED:` followed by the reason, anywhere in the prompt or command.
