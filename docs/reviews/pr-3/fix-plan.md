# PR #3 — Fix Plan

Derived from the three review reports in this folder. Decision taken: fix the
blockers on `feature/initial-implementation`, re-review, then merge to `main`.

Each item below is independently implementable. Every fix is TDD: write the
failing test first, watch it fail for the right reason, then fix.

---

## Batch A — data-loss and correctness (blocking, do first)

### A1. `MoveInstallation` corrupts every downward drag
**File:** `config/models.go:121-163`
**Evidence:** All 40 `(n, from, to)` permutations for n=2..5 were executed
against the real function. **19 of 40 fail — every downward move for n≥3.**
Every `to == from+1` is a total no-op.

```
n=3 from=0 to=1  got=ABC   want=BAC
n=5 from=0 to=4  got=BCDAE want=BCDEA
n=5 from=3 to=4  got=ABCDE want=ABCED
```

All 20 upward moves are correct. The bug is the off-by-one at `:151-153`. The
`if len(installations) == 2` branch at `:134` is not an optimisation — the
general path is also wrong for n=2, and the special case exists to hide it.

**Fix:** delete the `len==2` special case and replace the whole body with a
straightforward remove-then-insert. Removing the item shifts every later index
down by one, so the insertion index is `toIndex` when moving up and `toIndex`
is already correct after removal when moving down — the existing `adjustedTo--`
is the error.

**Test first:** table-driven over all `(n, from, to)` for n=2..6, comparing
against a reference remove-then-insert. The existing test
(`config/models_test.go:40`) uses a 2-element region and therefore only
exercised the hack — replace it, don't extend it.

### A2. Corrupt config destroys user data and its backup
**Files:** `app.go:70-75`, `app.go:100-107`, `config/config.go:299`
**Failure path:** `LoadConfig` fails → `log.Printf` warning (discarded entirely
in production builds, `build_production.go:12`) → `cm.config` stays the empty
map → `OnShutdown` unconditionally calls `SaveConfig()` → `createBackup()`
copies the *corrupt* file over `.backup`, then writes `{"version":1,"data":{}}`.
Original and backup both destroyed, silently.

**Fix:** track load success on the manager. If the config was never
successfully loaded, `SaveConfig` must refuse and return an error rather than
overwrite. `createBackup` must never overwrite a good backup with a file that
failed to parse. Surface the failure to the user through a bound method — a
log line is not a user-visible error in a tray app with no console.

**Test first:** write a corrupt `config.json` into `t.TempDir()`, run
load-then-shutdown, assert the original file is byte-identical afterwards and
that the error was surfaced.

### A3. Exiting the launcher kills every running game
**Files:** `launcher/manager.go:173`, `launcher/manager.go:380`
`exec.CommandContext(im.ctx, ...)` binds each child to the manager's context;
`Shutdown()` calls `im.cancelFunc()`, so Go kills all children. The comment at
`:383` claims the opposite behaviour.

Requirement §2.5 is that launched games are independent — quitting the
launcher must not close them.

**Fix:** use `exec.Command` for the child process. Keep the context for the
manager's own monitoring goroutines only. Make `Shutdown()` stop tracking
without terminating.

**Test first:** launch a long-running child, call `Shutdown()`, assert the
process is still alive, then clean it up explicitly.

---

## Batch B — silent state loss (blocking)

### B1. Two settings managers, one file, two formats
**Files:** `config/settings.go:24-60` vs `config/config.go:28-79`
Both resolve to `%APPDATA%/MapleLauncher/settings.json`. One writes flat, the
other writes `{"version":1,"data":{...}}`. `SettingsManager.Load`
(`settings.go:54`) unmarshals a versioned file into a pre-populated struct: no
keys match, unmarshal succeeds, and saved window state plus
`minimizeToTrayOnClose` are silently discarded. `main.go:24` uses exactly this
read for startup geometry, and the on-disk format flip-flops between runs.

**Fix:** one manager owns `settings.json`. Delete or fully delegate the other.
The versioned wrapper is the correct format; keep it and migrate any flat file
found on disk.

**Test first:** write a versioned settings file, load it, assert window state
survives. Then write a flat one and assert it migrates rather than resetting.

### B2. Validation parity — TS is stricter than Go
**Files:** `frontend/src/lib/validation.ts:113-122` vs `validation/validation.go:181-196`
The TS layer enforces an executable-extension check that Go **deliberately
disabled** (the Go source comments it "should be a warning, not an error"). The
UI therefore blocks executables the backend would accept. Separately, TS uses
trimmed length for the 100/50-char limits where Go uses untrimmed `len()`.

**Fix:** make TS match Go exactly in both places. Go is authoritative.

---

## Batch C — frontend defects (blocking)

- **C1** `RenameRegionDialog.tsx:69-80` closes before the async `RenameRegion`
  resolves — a failure loses the user's input silently. Await, then close.
- **C2** `EditEntryDialog.tsx:168-172,191-195` and `DeleteEntryDialog.tsx:47-52`
  swallow `DeleteCustomIcon` failures into `console.warn`. Surface a
  destructive toast.
- **C3** `sanitizeInstallationName` is applied to the `region`, `path`, and
  `args` fields in the Add/Edit dialogs — wrong sanitizer per field, corrupts
  input. Use the matching sanitizer for each.

---

## Batch D — build and test integrity (blocking)

### D1. Clean checkout does not build
`assets_dev.go:10` embeds `frontend/dist/placeholder.json`, deleted in
`549a6b5`. `.gitignore:42-43` still carries the `!frontend/dist/placeholder.json`
allow-rule, so tracking it was clearly the intent. `git log --all` on that path
shows it deleted and restored **ten times** — this spot is chronically
unstable.

**Fix:** restore the file and add a CI step that builds from a clean checkout
*before* any generation step, so the next deletion is caught.

### D2. Test isolation is broken
All config paths derive from the process-global `APPDATA`
(`config/config.go:196-202`). Running the packages together fails
(`integration_test.go:236,248`); running `./config/` alone passes. This is what
`test.sh` and CI's six sequential invocations are working around — and it means
running the suite writes to the developer's real `%APPDATA%\MapleLauncher\`.

**Fix:** inject the base path (constructor parameter or interface) instead of
reading the global. Then collapse CI back to a single `go test ./...` and add
`-race`, which currently never runs and would have caught D3.

### D3. Data races
`launcher/manager.go:250-263` reads `currentProcess.Status` at `:252` and writes
it at `:262` after releasing `processLock`, racing the monitor goroutine writing
under lock at `:812-829`. The nested goroutine reads `Cmd.ProcessState`
(`:791,795,796`) while `Cmd.Wait()` (`:815`) writes it.

**Fix:** all `Status` access under `processLock`; use `Cmd.Wait()`'s return
rather than polling `ProcessState`.

### D4. Windows liveness probe is wrong
`manager.go:799` uses `Signal(syscall.Signal(0))`, which errors on Windows for
any non-Kill signal regardless of liveness — it would mark every healthy launch
as failed. It is currently neutered only because a 100ms sleep sets
`Status=Running` before the 2s goroutine's `== Starting` guard. Correctness
rests on a sleep race.

**Fix:** drop the probe; rely on the `Cmd.Wait()` monitor for termination.

---

## Not in scope for this fix pass

These are missing features, not defects, and each deserves its own
`/spec-task` cycle:

- **Icon extraction is a stub.** `icons/extractor.go:199-222` returns a
  synthetic RGB gradient without opening the PE file. `ExtractIconFromPE`
  (`:398`) returns "requires Windows-specific implementation";
  `readPEResources` (`:411`) returns an empty map; `parseICO`/`FindBestIcon`
  are unreachable. Requirement §2.2.
- **Icons never render.** `InstallationItem.tsx:89` puts a raw `C:\...` path in
  `<img src>`, which cannot resolve in a webview, so even custom uploaded icons
  fall through to the text badge. Needs a bound method returning image bytes or
  a data URL.
- **Region editing** is absent from the edit dialog (§2.3.2).

## Verification before merge

1. `go build ./...` from a clean checkout, with no generation step first.
2. `go test -tags=dev ./... -count=1 -race` as a **single** invocation.
3. `wails3 generate bindings && cd frontend && npm ci && npm run build`.
4. Re-run all three reviewer agents.
5. Work the manual Windows checklist in
   `requirements-and-correctness.md` — nothing about tray behaviour, window
   state, icon rendering, or actually launching a game has been verified on
   Windows by any automated check.
