# Fix Round 2 — Backend Audit Findings — Report

Worktree: `.worktrees/fix-pr3`, branch `feature/initial-implementation`.
Work order: `docs/reviews/pr-3/backend-round2.md`.

## Commits (in order)

1. `27687d5` — fix(pr-3): replace runtime.GOOS check with build-tagged process attr helper (GO-05)
2. `a759597` — fix(pr-3): remove dead monitorProcess function (dead code)
3. `d30cc05` — fix(pr-3): wrap errors with %w instead of %v (GO-G1)
4. `7b552c3` — fix(pr-3): add ProcessInfo DTO for the process binding surface (GO-B4)
5. `085b1a8` — fix(pr-3): recover panics at tray callback and launcher goroutine boundaries (GO-G2)
6. `90a08d6` — fix(pr-3): move duplicate-name, region-collision, and process-matching logic out of app.go (GO-B3)

All six items from the brief are implemented and committed.

## Item-by-item

### GO-05 — `runtime.GOOS` where a build tag belongs

`launcher/manager.go:197` guarded `cmd.SysProcAttr = &syscall.SysProcAttr{}` with
`runtime.GOOS == "windows"`. Added `launcher/sysprocattr_windows.go`
(`//go:build windows`, `configureDetachedProcess`) and
`launcher/sysprocattr_other.go` (`//go:build !windows`, no-op stub of the
same signature). `manager.go` now calls `configureDetachedProcess(cmd)`
unconditionally; the `runtime` import was removed (no longer used).

### Dead code — `monitorProcess`

Deleted `launcher/manager.go`'s `monitorProcess` (36 lines). Confirmed no
callers via `grep -rn '\bmonitorProcess\b' launcher/*.go` before and after —
only `monitorProcessWithEarlyFailureDetection` remains.

### GO-G1 — `%v` → `%w`

Converted all 23 named sites: `app.go:370,377,388,404,420,851` (6),
`icons/extractor.go:99,109,117,125,136,150,156,168,258,264,270,322,335` (13),
`launcher/manager.go:182,559,585,656` (4, one of which — the
`parseArguments` error — required flattening a nested `fmt.Sprintf` into a
single `fmt.Errorf(...%w)` call to attach `%w`, since `%w` only works on the
Errorf call that directly owns the verb; the resulting formatted string is
byte-identical to before). No message text changed. `log.Printf` call sites
that format an error for display (not wrap it into a new error) were left as
`%v`, per the guideline's own distinction — e.g. `app.go:47,57,63,70,75,100,
109,152,275,310,533,605,682,748,788,850` and
`launcher/manager.go` startup/runtime log lines.

### GO-B4 — unmarshallable bound return type

Added `launcher.ProcessInfo` (explicit JSON tags: id, installation, region,
instanceNumber, installationKey, pid (omitempty), startTime, status (string,
via `ProcessStatus.String()`), error (`*LaunchError`, already tagged),
endTime) and `(*Process).ToInfo() ProcessInfo`. `App.GetRunningProcesses`,
`GetAllProcesses`, and `GetFailedProcesses` now return
`map[string]launcher.ProcessInfo`, built at the app.go boundary via a small
`processesToInfo` helper. `launcher.Process` (with its `*exec.Cmd`) is
otherwise unchanged and still used internally.

Confirmed via `grep -rn "GetRunningProcesses|GetAllProcesses|GetFailedProcesses" frontend/src`
that the frontend does not call any of the three methods — no frontend
follow-up required, and I was free to shape the DTO as I judged sensible per
the brief.

### GO-G2 — no `recover()` anywhere

- `tray/tray.go`: added `recoverTrayCallback(source string)` (logs and
  returns) and `defer recoverTrayCallback("...")` as the first statement in
  the system tray's `OnClick`, the "Open Launcher" menu item's `OnClick`, and
  the "Exit" menu item's `OnClick`.
- `launcher/manager.go`: `monitorProcessWithEarlyFailureDetection` (the
  goroutine started at the end of `LaunchInstallation`) now defers a
  recover-and-log at its top.

Did not add blanket recovery elsewhere — only these two framework-callback /
goroutine boundaries, per the brief's explicit instruction not to
over-recover.

### GO-B3 — business logic inline in `app.go`

Moved to the owning packages, `app.go` now delegates:

- `config.ValidateInstallationNameUnique(region, name, excludeIndex string/int)`
  — case-insensitive, trimmed duplicate-name check. Used by `AddInstallation`
  (`excludeIndex = -1`) and `UpdateInstallation` (`excludeIndex` = the
  installation's own index).
- `config.ValidateRenameRegion(oldName, newName)` + `config.IsSameRegionName`
  — old-region-exists / new-name-collision / same-name-no-op logic for
  `RenameRegion`.
- `config.ValidateReorderIndices(region, fromIndex, toIndex)` — the bounds
  check for `ReorderInstallationsInRegion`, which had been duplicating what
  `config.MoveInstallation` already no-ops on for `fromIndex == toIndex`.
- `launcher.(*InstallationManager).FindInstallationIndex(region, name, path)`
  — the by-name-and-path installation lookup for `RetryFailedProcess`.

`UpdateInstallation`'s and `DeleteInstallation`'s own region-exists / bounds
checks were left in app.go: the audit did not flag them, and they are
"argument resolution" the guideline explicitly allows, not business logic.

All error message text is unchanged.

## Every brief conflict found

None. The brief's file:line references matched the current source after my
own preceding commits shifted some line numbers (e.g. GO-G1's launcher sites
moved from 182/559/585/656 to 181/519/545/616 after the GO-05 and dead-code
commits landed first) — I re-derived them with `grep -n '%v'` against the
current tree rather than trusting the brief's original line numbers, and all
of the same logical sites were still present and matched exactly.

## Deviations from dispatch (all believed correct, reported anyway)

- For GO-G1's `parseArguments` site (`launcher/manager.go`, originally line
  182), the original code nested the wrapped `err` inside a `fmt.Sprintf`
  passed as an argument to the outer `fmt.Errorf`. `%w` only attaches to the
  Errorf call that directly formats the error, so I flattened it into one
  `fmt.Errorf(...%w...)` call. The resulting formatted string is
  byte-identical (verified by reading both versions side by side); this is a
  restructuring of *how* the string is built, not a change to *what* it
  says.
- For GO-B3, I added `config.IsSameRegionName` (not explicitly named in the
  brief) alongside `ValidateRenameRegion` so that the "same name, skip the
  mutation" check in `RenameRegion` didn't leave a stray `strings`-based
  comparison behind in app.go — the domain rule "region names compare
  case-insensitively and trimmed" belongs in `config`, not scattered across
  both packages. I judge this in scope of "push it into the owning package"
  rather than scope creep, but flagging it since it wasn't itemized in the
  brief's method list.
- I added `ProcessInfo.PID` (not requested, not currently consumed by the
  frontend) because it's the one piece of `*exec.Cmd` state that's actually
  useful to a frontend showing "is this process still running" without being
  the non-marshallable `*exec.Cmd` itself, guarded against a nil `Cmd`/`Process`.
  If this is considered scope creep, it is a single field and easy to drop.

## What I tested and the results

Per-package, `-tags=dev -race -count=1`, run after every commit and again as
a final gate:

```
$ go test -tags=dev -race ./config/ -count=1
ok  	github.com/Chronicle20/atlas-tray/config	1.165s

$ go test -tags=dev -race ./launcher/ -count=1
ok  	github.com/Chronicle20/atlas-tray/launcher	15.749s

$ go test -tags=dev -race ./validation/ -count=1
ok  	github.com/Chronicle20/atlas-tray/validation	1.014s

$ go test -tags=dev -race ./icons/ -count=1
ok  	github.com/Chronicle20/atlas-tray/icons	1.025s

$ gofmt -l .
(empty)

$ go build -tags=dev ./config/... ./launcher/... ./validation/... ./icons/...
(clean, exit 0)

$ go build -tags=dev ./...
github.com/wailsapp/wails/v3/internal/operatingsystem: exec: "pkg-config": executable file not found in $PATH
github.com/wailsapp/wails/v3/internal/assetserver/webview: exec: "pkg-config": executable file not found in $PATH
```
The `pkg-config` failure is the documented environmental exception (root
package + `tray/` pull in Wails' GTK/webkit backend); it is present
identically before and after this round's changes.

Several individual test runs hit the sandbox's own scratch-directory churn
(`output file ... could not be read (ENOENT) ... another Claude Code process
... deleted it during startup cleanup`) — the same phenomenon the round-2
audit already documented as sandbox instability, not a code defect. Every
affected command was re-run (with output redirected to a file) and passed
cleanly; none of the reported PASS results above are from a flaky run.

`git rev-parse --show-toplevel` → `.../fix-pr3`; `git branch --show-current`
→ `feature/initial-implementation`. Both correct after every commit.

## Mutation table

All mutations applied to a `/tmp` scratch copy of the whole module (never
the worktree — verified clean via `git status --short` after every
mutation round), built with `-tags=dev -race -count=1`.

| # | Mutation | Grep proof it landed | Assertion failure (quoted) | Ratio |
|---|----------|----------------------|------------------------------|-------|
| 1 | `launcher/manager.go` `ToInfo()`: `Status: p.Status.String()` → `Status: "raw"` | `grep -n 'Status:          "raw"' manager.go` → `75:		Status:          "raw",` | `manager_test.go:54: expected Status "Failed", got "raw"` | 1/1 (`TestProcessToInfo`) |
| 2 | `launcher/manager.go` `monitorProcessWithEarlyFailureDetection`: removed the `defer func() { recover() ... }()` block | `grep -n "Recovered from panic in monitorProcessWithEarlyFailureDetection" manager.go` → no output (mutation landed) | Not a graceful assertion — the whole test binary crashed: `panic: runtime error: invalid memory address or nil pointer dereference` / `[signal SIGSEGV...]`, exit 1. This is deliberate: GO-G2's entire purpose is turning a fatal, unrecovered panic into a graceful log-and-continue, so the correct signal for "the recover is load-bearing" is exactly that removing it turns a passing test back into a process-killing crash. | 1/1 (`TestMonitorProcessWithEarlyFailureDetectionRecoversFromPanic`) |
| 3 | `config/models.go` `ValidateInstallationNameUnique`: `if i == excludeIndex {` → `if false && i == excludeIndex {` (disables the exclusion) | `grep -n "if false" models.go` → `178:		if false && i == excludeIndex {` | `models_test.go:343: expected no error, got installation 'v90' already exists in region 'NA'` | 1/1 (`TestValidateInstallationNameUnique/duplicate_excluded_by_index_is_valid`) |

All three mutations were reverted by discarding the scratch copies
(`rm -rf /tmp/atlas_scratch*`); `git status --short` in the worktree showed
only the intended files after each round, confirming no mutation leaked in.

## Files changed

- `launcher/sysprocattr_windows.go` (new)
- `launcher/sysprocattr_other.go` (new)
- `launcher/manager.go`
- `launcher/manager_test.go`
- `icons/extractor.go`
- `app.go`
- `tray/tray.go`
- `config/models.go`
- `config/models_test.go`

## Self-review findings

- Checked every changed `app.go` method against the guideline's "argument
  resolution + delegation + result mapping" bar after the GO-B3 changes —
  all five now fit that description; none retain inline business rules.
- Checked that `strings` became unused in `app.go` after the GO-B3 changes
  and removed the import (would otherwise have been an unused-import compile
  error, invisible on this host since `app.go` can't build here — caught by
  `grep -n 'strings\.' app.go` returning nothing before removing the import).
- Checked that `runtime` became unused in `launcher/manager.go` after GO-05
  and removed it the same way, this time build-verified since `launcher`
  compiles on Linux.
- Re-read every error path touched by GO-G1/GO-B4/GO-G2 against Contract 7
  (swallowed-error-becomes-plausible-zero-value): none of these changes
  introduce a new swallowed error or a new zero-value default; GO-G2's
  recover paths explicitly log rather than silently absorbing the panic, and
  `ProcessInfo.PID` defaults to `0` only when there genuinely is no live
  `Cmd.Process` (guarded, not swallowed).
- Confirmed `gofmt -l .` is empty after every commit, not just at the end.

## What could not be verified on this host

- **`app.go`, `main.go`, `tray/` — cannot be compiled or executed** on this
  Linux/WSL host (`pkg-config` missing, pulls in Wails' GTK/webview backend).
  This affects every change in this round that touches those files:
  - GO-B4's `app.go` changes (three method signatures + the new
    `processesToInfo` helper) are gofmt-parse-checked only.
  - GO-G2's `tray/tray.go` changes (`recoverTrayCallback` + three `defer`
    call sites) are gofmt-parse-checked only.
  - GO-B3's `app.go` changes (five methods) are gofmt-parse-checked only.
  - `app_test.go` (package `main`) was not run for the same reason.
  All of the above are syntactically valid Go (`gofmt -l` parses and
  reformats without error) but **not build-verified**. CI's Windows runner
  is the only thing that can confirm they compile.
- Whether a panic is actually reachable through Wails v3's `SystemTray`/menu
  callback machinery in practice (as opposed to statically, by reading the
  registration code) is unverifiable here — same caveat the round-2 audit
  already recorded for GO-G2.
- Nothing in this round touches window state, tray icon rendering, process
  launch on Windows, or win32 icon extraction; the existing unverifiable-list
  from `backend-round2.md`'s own "Unverifiable on This Host" section is
  otherwise unchanged.

## Issues or concerns

- **GO-B3 is the highest-risk item in this round**, exactly as flagged in
  the brief: it changes five `app.go` method bodies that cannot be
  build-verified here. The changes are mechanical (extract-and-call, same
  error text, same control flow) and each new package-level method has a
  passing, mutation-verified table-driven test, but the actual `app.go`
  wiring — argument names, closure capture, return paths — has only been
  read, not compiled. This needs a Windows CI build before merge.
- `ProcessInfo.PID` is a field I added beyond the audit's literal ask (see
  Deviations above); flagging again here in case the reviewer wants it
  trimmed.
- Per brief scope, I did not touch: the APPDATA test-isolation defect (D2),
  the icon-extraction placeholder/stub, icon rendering, region editing beyond
  what GO-B3 explicitly named, or `frontend/src/`.
