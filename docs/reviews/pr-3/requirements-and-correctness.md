# PR #3 — Requirements Coverage & Correctness Review

Branch under review: `review/pr-3` (worktree of PR #3, 69 commits, ~18k lines).
Spec: GitHub issue #1, "MapleStory Launcher — Requirements Specification (v0.4)".
Reviewer scope: requirements coverage + correctness. Style/guideline conformance is
covered by separate reviewers and is deliberately out of scope here.

Verification environment: Linux/WSL, Go 1.27. `go test` was run against
`./config ./launcher ./icons ./validation`. `./tray` and the root package do not
build on Linux (missing `pkg-config` / GTK, and `frontend/dist` is absent).
**Nothing tray-, window-, win32- or launch-related was verified at runtime.**

---

## Executive Summary

The branch is a broad, competent-looking implementation: the config schema matches
the spec, the versioned-migration layer is real, the launcher genuinely tracks
concurrent processes, and the React UI covers add/edit/delete/reorder/rename. It is
substantially further along than the abandoned `feature/initial-wails-setup` attempt,
and the tray does use a real custom `icon.ico` (6-image ICO, verified header) rather
than the "removed custom icon" workaround from PR #2.

However it is **not mergeable as-is**. Four independent defects are severe:

1. **Drag-and-drop reorder is broken for every downward move** in any region with
   3 or more entries. 19 of the 40 possible (n, from, to) combinations for n∈{2..5}
   produce the wrong order; adjacent downward drags are complete no-ops. Verified
   exhaustively by executing the real `MoveInstallation` code
   (`config/models.go:121-163`). The `len(installations) == 2` special case at
   `models.go:134` is not an optimisation — it is a patch over the same off-by-one,
   and the only test that exists uses exactly that 2-element case.
2. **A user's config can be silently destroyed on the next clean exit** if
   `config.json` fails to parse at startup (`app.go:70` logs and continues with an
   empty map; `app.go:102` then writes that empty map back over the file, after
   `createBackup()` has already overwritten the last good backup with the corrupt
   bytes).
3. **Executable icon extraction is not implemented at all.**
   `icons/extractor.go:199` returns a hard-coded RGB gradient placeholder for every
   executable. The frontend never calls the icon bindings anyway
   (`InstallationItem.tsx:88`), so items render either a raw `file://`-less Windows
   path in an `<img src>` (which will not load in the webview) or a literal "MS"
   text badge. Spec §2.2's icon requirement is effectively absent.
4. **Exiting the app kills every running MapleStory instance.** Processes are
   started with `exec.CommandContext(im.ctx, ...)` (`launcher/manager.go:173`) and
   `Shutdown()` cancels that context (`manager.go:380`) — Go's documented behaviour
   is to `Kill()` the child. The comment two lines below at `manager.go:383` claims
   the opposite ("we'll just log the running processes and let them continue").

Two further items block a confident merge even though they cannot be proven here:
the minimize-to-tray path is wired through a JS event listener that has no ability
to cancel a window close (`App.tsx:35`, `main.go:57-59`), and tray initialisation
has no `recover()` despite the panic history that killed PR #2.

Counts: **11 requirements fully covered, 9 partial, 4 absent.**

---

## Requirements Coverage Table

| # | Requirement (issue #1) | Status | Evidence |
|---|---|---|---|
| 2.1a | Runs in background with a tray icon | **Implemented** (unverifiable on Linux) | `tray/tray.go:33-89`; `main.go:63-77`. Real 6-image ICO embedded at `tray/icon.ico` (`//go:embed`, `tray.go:12-14`), header verified `00 00 01 00 06 00`. |
| 2.1b | **Left-click shows window if hidden** | **Partial** | `tray/tray.go:56-58` binds `OnClick` to `toggleMainWindow()` (`tray.go:92-118`), which *hides* the window if it is already visible. Spec says show-if-hidden only. |
| 2.1c | Right-click → `Open Launcher` / `Exit` | **Implemented** (unverifiable) | `tray/tray.go:61-83`. Menu built with `application.NewMenu()`, `Open Launcher` → `ShowMainWindow`, separator, `Exit` → `quitCallback` (defaults to `app.Quit()`, `tray.go:27-31`). |
| 2.2a | Scrollable list segmented by region | **Implemented** | `App.tsx:319-334` maps regions to `RegionSection`. No explicit scroll container, but page-level scroll works. |
| 2.2b | Each region collapsible/expandable | **Implemented** | `RegionSection.tsx:45,63-65,88-108,124`. Collapse state is component-local and resets on every `loadConfig()`; not persisted (not required). |
| 2.2c | Regions sorted alphabetically | **Implemented** | `App.tsx:281` `Object.keys(config).sort()`. Go-side `Config.GetRegions()` (`config/models.go:94-111`) also sorts correctly — the hand-rolled O(n²) exchange sort **is correct**, exhaustively equivalent to `sort.Strings`; it is merely wasteful. Note `GetRegions()` is never called from the frontend. |
| 2.2d | Item shows icon (custom, else extracted from exe) | **Absent** | `icons/extractor.go:199-222` — `extractFromExecutable` never touches the PE file; it returns `createPlaceholderIcon()` (a 32×32 RGB gradient, `extractor.go:226-246`). `ExtractIconFromPE` (`extractor.go:398`) returns "requires Windows-specific implementation". `readPEResources` (`extractor.go:411`) returns an empty map. No `_windows.go` file exists in `icons/`. |
| 2.2e | Item shows user-defined name | **Implemented** | `InstallationItem.tsx:100-102`. |
| 2.2f | Icons displayed at 32×32 | **Partial (cosmetic only)** | `InstallationItem.tsx:86-97` uses `w-8 h-8` (=32px) — correct box size — but `src={installation.icon}` is a raw Windows filesystem path (`C:\Icons\v90.png`) fed to a webview served from the Wails asset server; it will not resolve. `GetInstallationIconPath` / `GetInstallationIcon` bindings exist (`app.go:305`, `launcher/manager.go:598,622`) and are **never called from the frontend** (verified by grep over `frontend/src`). Fallback is a text "MS" badge, not an icon. |
| 2.2g | Clicking an item launches the executable | **Implemented** | `InstallationItem.tsx:81-84` → `App.tsx:135-166` → `app.go:243` → `launcher/manager.go:151`. |
| 2.2h | **Drag-and-drop reorder within a region** | **Partial — reorder is scoped correctly, but the move itself is buggy** | Scoping is correct: one `DndContext` per `RegionSection` (`RegionSection.tsx:126-149`), `sortableItems` are region-prefixed IDs, so cross-region drags are impossible. The move logic is wrong — see Bug #1. |
| 2.2i | Reordering persisted immediately | **Implemented** | `App.tsx:231` → `app.go:394` `ReorderInstallationsInRegion` → `ConfigManager.UpdateConfigSafely` (`config/config.go:452`) which validates, saves, and rolls back on failure. Persistence happens synchronously on drop. (The *contents* persisted are wrong; see Bug #1.) |
| 2.2j | Regions can be renamed | **Implemented** | `RegionSection.tsx:67-71,164-170` → `RenameRegionDialog.tsx` → `App.tsx:254` → `app.go:437` with sanitisation, name validation, and case-insensitive duplicate detection. Caveat: a pure case change ("na" → "NA") is treated as a no-op (`app.go:472-475`) and silently does nothing. |
| 2.2k | Regions auto-deleted when emptied | **Implemented** | `config/models.go:75-84`: `RemoveInstallation` deletes the map key when the slice reaches length 0. |
| 2.2l | Custom PNG icons may be associated | **Partial** | Upload path is complete: `AddEntryDialog.tsx:145` / `EditEntryDialog.tsx:188` → `app.go:325 UploadCustomIcon` → base64 decode → `ValidateCustomIcon` (real PNG magic-byte check, `icons/extractor.go:163-177`) → `SaveCustomIcon`. But the stored path is never rendered (see 2.2f), so a user who uploads an icon sees no icon. |
| 2.3 | JSON config, updated on user actions | **Implemented** | `config/config.go:135-172` atomic write via `.tmp` + `os.Rename`, with pre-write validation and a `.backup` copy. Format matches spec §3 apart from the version wrapper (`{"version":1,"data":{...}}`, `config/models.go:18-22`) — a documented, migratable deviation, and legacy unwrapped files are still read (`config/migration.go:59-73`). |
| 2.3.1 | Add: region (text + existing), name, path w/ picker, optional icon, optional args | **Implemented** | `AddEntryDialog.tsx:239-253` (input + `<datalist>` of existing regions), `:290-296` path + `OpenFilePickerDialog` (`app.go:812-837`, `.exe` filter), icon upload, args field. |
| 2.3.2 | Edit: name, path, icon, args, **and region** | **Partial — region is NOT editable** | `EditEntryDialog.tsx:299` the region `<Input>` is hard-coded `disabled`; `:206-211` returns the error "Changing regions is not yet supported. Please delete and re-add the installation." The Go `App.UpdateInstallation` (`app.go:571`) also has no cross-region move. Spec explicitly says "Region is editable." |
| 2.3.3 | Delete: confirmation "Are you sure you want to delete [Name] from [Region]?" | **Implemented** | `DeleteEntryDialog.tsx:104` renders exactly that sentence. Custom icon is cleaned up first (`:48`), then `DeleteInstallation` (`app.go:640`). Emptied region auto-removed via `models.go:79`. |
| 2.4 | Launch failure → error dialog, **prompt user to correct the path** | **Partial** | A destructive toast is shown (`App.tsx:158-163`) with a rich categorised message from `launcher.LaunchError` (`manager.go:56-64`, `:750-790`). There is no prompt/affordance to correct the path — no "Edit installation" action on the toast. |
| 2.5a | Multiple versions concurrently | **Implemented** | Per-launch `Process` record keyed by `region_name_instN_procM` (`manager.go:210-215`), atomic global counter (`manager.go:202`), separate mutexes for config/process/counter maps. Covered by a real test that spawns actual processes (`launcher/manager_test.go:463`). |
| 2.5b | Multiple instances of the *same* version concurrently | **Implemented** | `instanceCounters` map, `manager.go:205-208`; `CanLaunchConcurrently` always true (`manager.go:696`). Tested at `manager_test.go:487-546`. |
| 3.1a | `settings.json` at `%APPDATA%/MapleLauncher/` | **Implemented** | `config/config.go:196-202`. |
| 3.1b | `configPath` / `window` / `minimizeToTrayOnClose` fields | **Implemented (schema)** but see Bug #5 | `config/models.go:42-47`; defaults `800×600 @ 100,100`, `minimizeToTrayOnClose: true` (`models.go:50-63`). |
| 3.1c | Missing settings.json → defaults | **Implemented** | `config/settings.go:35-45`; `config/migration.go:78-81`. Covered by `first_run_test.go:18`. |
| 5a | Config human-readable / hand-editable | **Implemented** | `json.MarshalIndent` everywhere (`migration.go:129`, `settings.go:74`). |
| 5b | Graceful error handling on bad paths | **Implemented** | `validateInstallationForLaunch` (`manager.go:750`) checks existence, directory-vs-file, and zero-byte, each with a typed error + suggestion. |
| 5c | Window state remembered between sessions | **Partial** | Save path exists (`App.tsx:74-113`, debounced 500 ms, on `WindowDidMove`/`WindowDidResize`) and restore path exists (`main.go:27,42-46`). Undermined by Bug #5 (two writers, two incompatible formats, one file). Cannot be verified off-Windows. |
| 5d | **Closing window minimises to tray**, configurable, default true | **Partial / likely broken** | See Bug #6. `HandleWindowClose` (`app.go:221-241`) returns the right boolean, but nothing consumes it: `main.go:57-59` explicitly declines to register a close hook, and `App.tsx:35-45` listens to `common:WindowClosing` from JS, `await`s the binding, and discards the result. A JS listener cannot veto a native window close in Wails v3. |
| 4 | Wails v3, React+Vite, Tailwind, shadcn, Windows-only packaging | **Implemented** | `go.mod` (wails/v3), `frontend/vite.config.ts`, `frontend/src/components/ui/*`, `.github/workflows/main-build.yml` builds `windows-latest` amd64+arm64. |

**Totals: 11 fully implemented / 9 partial / 4 absent** (2.2d executable icon extraction,
2.3.2 region editing, plus the two functional halves of 2.2f/2.2l — icon rendering — which
are absent even though the storage half exists).

---

## Bugs Found

### CRITICAL

#### Bug 1 — `MoveInstallation` gets every downward move wrong; adjacent downward drags are no-ops
`config/models.go:121-163` (off-by-one at `:151-153`; masked by the special case at `:134`)

The index adjustment `if toIndex > fromIndex { adjustedTo-- }` is wrong for the
semantics the frontend actually uses. `RegionSection.tsx:75-82` passes dnd-kit's
`activeIndex`/`overIndex` straight through, which is `arrayMove` semantics: the
dragged item must end up **at** `toIndex` in the final array.

I copied the real `config` package into a scratch module and ran every
`(n, from, to)` for n ∈ {2,3,4,5}. 19 of 40 cases are wrong — precisely the 19
downward moves for n ≥ 3:

```
BAD n=3 from=0 to=1 got=[A B C] want=[B A C]     <-- no-op
BAD n=3 from=0 to=2 got=[B A C] want=[B C A]
BAD n=3 from=1 to=2 got=[A B C] want=[A C B]     <-- no-op
BAD n=5 from=0 to=3 got=[B C A D E] want=[B C D A E]
BAD n=5 from=0 to=4 got=[B C D A E] want=[B C D E A]
BAD n=5 from=3 to=4 got=[A B C D E] want=[A B C E D]  <-- no-op
... (all 19 downward cases fail; all 20 upward cases pass)
```

Every `to == from + 1` case is a **complete no-op**: the user drags an entry one
slot down, the backend reports success, `loadConfig()` re-renders, and the item
snaps back. Longer downward drags land one slot short.

The `len(installations) == 2` branch at `models.go:134` is not "an optimisation for
the common case" — the general path is *also* wrong for n=2 (`from=0,to=1` yields
`[A B]`, unchanged), and the hard-coded swap exists solely to hide that. The only
test of this function, `config/models_test.go:40`, uses `MoveInstallation("NA", 0, 1)`
on a 2-element region, i.e. it exercises nothing but the hack.

Fix: delete both the special case and the decrement, and use the standard
remove-then-insert-at-`toIndex`, or just `slices.Insert`/`slices.Delete`.

#### Bug 2 — A corrupt or unreadable `config.json` is overwritten with an empty config on the next clean exit
`app.go:70-75` (load failure tolerated) + `app.go:100-107` (unconditional save) +
`config/config.go:299-320` (`createBackup` runs before the write)

Reproduction:
1. `%APPDATA%\MapleLauncher\config.json` becomes unparseable (partial write, disk
   corruption, a bad hand edit — the spec explicitly invites hand editing).
2. `LoadConfig` fails; `recoverFromBackup` fails because no `.backup` exists yet
   (fresh install) or because the backup is stale. `app.go:71` logs
   `Warning: Failed to load installation configuration` and continues.
3. `cm.config` remains the empty map from `NewConfigManager` (`config.go:20-25`).
   The UI shows "No MapleStory installations configured."
4. User quits via tray → `OnShutdown` (`app.go:100`) calls `SaveConfig()`
   unconditionally. `validateConfig()` passes — an empty config is valid
   (`config.go:216-247` iterates zero entries). `createBackup()` (`config.go:299`)
   copies the *corrupt* file over `.backup`, destroying the last good backup.
   `atomicWriteVersionedConfig` then writes `{"version":1,"data":{}}`.

Result: original data gone, backup gone. There is no user-visible warning at any
point — the load failure is a `log.Printf` that goes to a console the user never sees
(and in `production` builds `log` is redirected to `io.Discard`, `build_production.go:12`).

Two independent fixes are needed: (a) do not save on shutdown if the load failed —
track a `loaded bool`; (b) do not overwrite `.backup` with data that failed to parse.

The same shape applies to settings: `OnShutdown` at `app.go:91` unconditionally
writes `settingsManager`'s in-memory state.

#### Bug 3 — Exiting the launcher kills every running MapleStory instance
`launcher/manager.go:173` + `manager.go:376-390`

`cmd := exec.CommandContext(im.ctx, installation.Path)` binds every child process
to the manager's context. `Shutdown()` calls `im.cancelFunc()` at `manager.go:380`.
Go's documented `CommandContext` behaviour: "The provided context is used to kill
the process (by calling os.Process.Kill) if the context becomes done before the
command completes." So `Exit` from the tray menu — via `App.OnShutdown`
(`app.go:110-112`) — force-kills all running games.

The comment at `manager.go:382-383` states the exact opposite:
`// Optionally terminate all running processes ... For now, we'll just log the
running processes and let them continue`. Someone wrote code they believed was a
no-op. This is not verifiable on Linux at runtime here, but the semantics are
unambiguous and the `TestShutdown` test (`manager_test.go:249`) never launches
anything, so it cannot catch it.

Fix: use `exec.Command` and manage the lifetime explicitly, or reserve the
cancellable context for something that should actually be cancelled.

#### Bug 4 — Executable icon extraction is a stub; icons never render in the UI
`icons/extractor.go:199-222`, `icons/extractor.go:398-408`, `icons/extractor.go:411-415`,
`frontend/src/components/InstallationItem.tsx:86-97`

`extractFromExecutable` does not open the executable. It does not even check that
the path exists — the comment at `:203-205` says so explicitly ("works even for
non-existent files ... useful for development and testing"). It returns a synthetic
32×32 gradient. `ExtractIconFromPE` returns an error string. `parseICO`
(`extractor.go:314`) and `FindBestIcon` (`extractor.go:363`) are written but
unreachable from any code path.

Independently, the frontend never asks for an icon at all: `GetInstallationIconPath`,
`GetInstallationIcon`, `RefreshInstallationIcons` and `GetCustomIconsDirectory` have
zero call sites in `frontend/src`. `InstallationItem.tsx:89` renders
`<img src={installation.icon}>` with a bare Windows path. A webview will not load
`C:\Users\...\custom-icons\v97_icon.png` from an HTTP-origin document, so
`onError` fires and the "MS" text badge is shown — for custom icons too.

Net effect: spec §2.2's icon requirement (custom icon, else extracted icon, at
32×32) does not work in any configuration, and the upload flow the user is offered
produces no visible result.

---

### IMPORTANT

#### Bug 5 — Two settings managers write the same file in two incompatible formats; window state can be silently lost
`config/settings.go:24-60` (unversioned) vs. `config/config.go:28-79` (versioned wrapper),
both resolving to `getSettingsPath()` = `%APPDATA%/MapleLauncher/settings.json`
(`config/config.go:196-202`). Both are instantiated by `App` (`app.go:28-33`) and both
are used: `app.go:42` (`SettingsManager.Load`), `app.go:66` (`ConfigManager.LoadSettings`),
`app.go:91` (`SettingsManager.Save` on shutdown), `app.go:171` (`ConfigManager.SetConfigPath` → versioned save).

`SettingsManager.Save` writes a flat `{"configPath":..., "window":..., "minimizeToTrayOnClose":...}`.
`ConfigManager.SaveSettings` writes `{"version":1,"data":{...}}`.

`SettingsManager.Load` (`settings.go:54`) does `json.Unmarshal(data, sm.settings)`
into an already-populated `DefaultSettings()`. Given a *versioned* file, none of the
JSON keys match any `Settings` field, so the unmarshal **succeeds and changes nothing**
— the saved window geometry and `minimizeToTrayOnClose` are silently discarded and
defaults (800×600 @ 100,100) are used. No error, no log line.

`main.go:24` reads the window state through `SettingsManager` specifically, so this
is exactly the read that determines the startup window geometry. Whether it bites
depends on which manager wrote last: `App.SetConfigPath` (`app.go:167-179`) writes
flat *then* versioned, leaving the file versioned; `OnShutdown` writes flat again.
The file format therefore flip-flops across runs, and any run that starts on a
versioned file loses the user's window position.

There should be exactly one settings owner. `ConfigManager`'s settings half
(`LoadSettings`/`SaveSettings`/`SetConfigPath`/`UpdateWindowState`/`SetMinimizeToTrayOnClose`,
`config.go:28-194`) duplicates `SettingsManager` entirely and should be deleted.

#### Bug 6 — Minimize-to-tray on window close is very likely non-functional
`main.go:57-59`, `app.go:219-241`, `frontend/src/App.tsx:33-45`

`main.go` contains a comment where the close hook should be:
`// Note: Window close handling will be implemented via frontend event listener`.
No `mainWindow.RegisterHook(events.Common.WindowClosing, ...)` is registered, and
`ApplicationShouldTerminateAfterLastWindowClosed: false` is set only under
`application.MacOptions` (`build_dev.go:22-24`, `build_production.go:29-31`) — it has
no effect on Windows.

The frontend handler (`App.tsx:35-45`) is an *async observer*: it `await`s
`HandleWindowClose()` and logs the result. It has no mechanism to cancel the close;
by the time the promise resolves the window is already closing (and the webview that
owns the promise is being torn down). `App.HandleWindowClose` does call
`a.HideMainWindow()` as a side effect, but on an already-closing window.

`app_test.go:11-46` tests only the boolean return value in isolation, and its
"minimize disabled" case is `t.Skip`ped (`app_test.go:32`) with the comment
"feature works as verified by manual testing". This is spec §5's last non-functional
requirement and it has no automated coverage and no working wiring.

**Must be manually verified on Windows before merge.** If it behaves as the code
reads, closing the window terminates the app (or leaves an orphaned tray icon).

#### Bug 7 — Tray initialisation is not defensive against the failure mode that killed PR #2
`tray/tray.go:34-89`, `main.go:63-68`

`Initialize()` guards only against `t.app.SystemTray.New()` returning `nil`
(`tray.go:38-42`). Wails' `SystemTray.New()` does not return nil on failure — the
PR #2 history ("Fix system tray icon panic by removing custom icon") indicates it
**panics**. There is no `defer func() { recover() }()` anywhere in `Initialize`,
`SetIcon` (`tray.go:45`), `SetMenu` (`tray.go:85`) or `mainWindow.Hide()`
(`tray.go:88`). `main.go:64` handles a returned `error` and falls back to showing the
window — a fallback that can never be reached, because a panic unwinds straight past it.

So the answer to "was the panic actually fixed or worked around": it was *changed*
(a real 6-image ICO is now embedded, `tray/icon.ico`, header `00 00 01 00 06 00`,
first entry 256×256 32bpp — a legitimate file, unlike whatever PR #2 used), but the
error handling is defensive against the wrong thing. To make `main.go:64-68` a real
fallback, `Initialize` needs a `recover()` that converts the panic into the error it
already claims to return.

Additionally: `tray.go:88` calls `t.mainWindow.Hide()` unconditionally at the end of
`Initialize`, and `main.go:70-72` may then `Show()` it. Two window-state transitions
during startup; each fires `common:WindowDidShow`/`Hide` and therefore a settings
write (`App.tsx:52-70`). Harmless but noisy.

#### Bug 8 — Data races on `Process.Status` and `Cmd.ProcessState`
`launcher/manager.go:250-263`, `manager.go:791-798`

`LaunchInstallation` releases `processLock` at `manager.go:250`, then reads
`currentProcess.Status` at `:252` and **writes** it at `:262` with no lock held —
concurrently with `monitorProcessWithEarlyFailureDetection`, which writes the same
field under `processLock` (`manager.go:812-829`) and from a second nested goroutine
(`manager.go:801-810`). The nested goroutine also reads `process.Cmd.ProcessState`
(`manager.go:791`, `:795`, `:796`) while `process.Cmd.Wait()` (`manager.go:815`)
writes it — `exec.Cmd.ProcessState` is documented as valid only after `Wait` returns.
`TerminateProcess` (`manager.go:352`) likewise reads `process.Status` after
`RUnlock`.

CI never runs `-race` (`.github/workflows/pr-build.yml:52-60`), so this is invisible
today. Recommend adding `-race` to the test step; it will very likely fire on
`TestConcurrentLaunchScenarios`.

#### Bug 9 — The 2-second "responsiveness" check is dead-on-Windows logic
`launcher/manager.go:799`

`process.Cmd.Process.Signal(syscall.Signal(0))` is used as a liveness probe. On
Windows, `os.Process.Signal` returns an error for **any** signal other than `Kill`
regardless of whether the process is alive. So on the target platform this branch
would mark every healthy game as `LaunchErrorEarlyTermination` two seconds after
launch — except that it is neutered by chance: `LaunchInstallation` sets
`Status = ProcessStatusRunning` at `manager.go:262` after a 100 ms sleep, and the
goroutine's guard is `if process.Status == ProcessStatusStarting` (`manager.go:802`).
The correctness of the feature depends on a 100 ms sleep winning a race against a
2 s sleep. Under load or with the race in Bug 8, it can invert.

Same class: `TerminateProcess` (`manager.go:362`) tries `Signal(syscall.SIGTERM)`
first, which on Windows always fails, so the "graceful" path is never taken and it
always hard-`Kill()`s. Functionally OK, but the code does not do what it says.

#### Bug 10 — `frontend/dist/placeholder.json` is not tracked, so `-tags=dev` cannot build from a clean clone
`assets_dev.go:10`

```
$ go build -tags=dev ./...
assets_dev.go:10:12: pattern frontend/dist/placeholder.json: no matching files found
$ git ls-files frontend/dist
(empty)
```

The entire purpose of the `dev` tag is to let the Go side build/test without a built
frontend, and the one file it needs is untracked. CI hides this because it runs
`npm run build` before... no — it does not: `pr-build.yml:52-60` runs the Go tests
*before* `npm run build` at `:66`. CI passes only because `wails3 generate bindings`
(`pr-build.yml:44`) happens to create `frontend/dist`. That is an accidental
dependency. Any developer running the documented `./test.sh` on a clean checkout
gets a build error.

---

### MINOR

- **`test.sh` does not pass `-tags=dev`** (`test.sh:9-23`), so it fails on a clean
  checkout even when CI passes. It is also not `chmod +x`-independent — it hard-codes
  the same package list as CI, so the two will drift.
- **`Config.RenameRegion` (`config/models.go:113-118`) silently clobbers** if
  `newName` already exists: `c[newName] = installations; delete(c, oldName)` destroys
  the target region's entries. `app.go:464-470` guards this case-insensitively, so it
  is not reachable today — but the model method is a footgun and is exported.
- **Case-only region rename is a silent no-op.** `app.go:472-475` returns `nil`
  when old and new differ only in case, and the UI reports "Region renamed
  successfully". You cannot fix `na` → `NA`.
- **`RepairConfig` (`config/config.go:481-500`) is dead code** — no non-test caller.
  Were it wired up, its last resort (`cm.config = make(Config); cm.SaveConfig()`)
  is the same data-destruction path as Bug 2.
- **`monitorProcess` (`launcher/manager.go:269-303`) is dead code** — superseded by
  `monitorProcessWithEarlyFailureDetection`, never called outside tests.
- **`LaunchInstallation` holds `configLock.RLock()` across a 100 ms sleep**
  (`manager.go:152-153`, `:245`). Every launch blocks `UpdateConfig` for 100 ms, and
  every launch blocks the Wails binding call (and therefore the UI) for 100 ms.
- **`parseArguments` (`manager.go:441-501`) treats `'` as a quote character.** On
  Windows, `'` is an ordinary character; `-name Bob's` will be parsed as an unclosed
  quote and rejected with "unclosed quote in arguments". It also silently drops
  empty quoted arguments (`""` produces no argv entry, `:496`) and strips the
  backslash before `\"` even outside quotes.
- **Unused binding surface.** `GetRunningProcesses`, `GetAllProcesses`,
  `TerminateProcess`, `GetProcessError`, `GetFailedProcesses`, `RetryFailedProcess`,
  `ValidateInstallation`, `CleanupCompletedProcesses`, `GetInstallationIconPath`,
  `RefreshInstallationIcons`, `GetCustomIconsDirectory`, `GetSettings`,
  `SetMinimizeToTrayOnClose`, `SetConfigPath`, `ValidateSettings`,
  `GetValidationErrors`, `SanitizeInstallationInput`, `ValidateCustomIconData`
  (`app.go`, ~18 methods) have **zero** call sites in `frontend/src`. That is roughly
  half of the 27 KB binding surface — untested-in-integration public API.
- **React `key={`${region}-${index}`}`** (`RegionSection.tsx:139`) is index-based,
  and the dnd-kit sortable IDs are the same index-based strings
  (`RegionSection.tsx:85`). After a reorder the IDs are reused for different items;
  this works only because the whole config is refetched. It will produce visual
  glitches if optimistic local reordering is ever added.

---

## Test Quality

~3,500 lines across 12 test files. The distribution is uneven: some of it is
genuinely good, a meaningful fraction asserts trivia or asserts a mock.

**Genuinely valuable:**
- `launcher/manager_test.go:463-725` `TestConcurrentLaunchScenarios` — spawns real
  child processes (`/bin/sleep`), verifies instance counters, instance numbers,
  per-installation grouping, and counter decrement after completion. This is real
  behavioural coverage of spec §2.5. **But see the caveat below.**
- `config/migration_test.go` (454 lines) — legacy↔versioned round-trips, future-version
  rejection, `IsLegacyConfig`/`IsLegacySettings` discrimination. Real, meaningful.
- `launcher/error_handling_test.go:44-175` — `validateInstallationForLaunch` against
  a directory, a zero-byte file, a missing path; `categorizeStartupError` against
  real error strings. Good.
- `icons/extractor_test.go:177-296` — `SaveCustomIcon` / `ValidateCustomIcon` /
  `DeleteCustomIcon` including the path-traversal guard. Good.
- `first_run_test.go` (316 lines) — sets `APPDATA` to a temp dir with proper restore,
  asserts directory/file creation and default values. Good.

**Tests that cannot fail / test nothing:**
- `app_test.go:64-70` — the entire body is
  `_ = app.ToggleMainWindow; _ = app.ShowMainWindow; ...`, i.e. taking method values
  and discarding them. This is a compile-time check dressed as a test. The comment
  admits it: "Can't test actual toggle/show/hide with mock window as it causes panic".
- `app_test.go:28-33` — `t.Skip` with the justification "feature works as verified by
  manual testing". This is the *only* test of `minimizeToTrayOnClose == false`, which
  is the configurable half of spec §5's close behaviour.
- `icons/extractor_test.go:134-176` — `TestAbsFunction` and `TestIconSizes` assert
  that `abs(-5) == 5` and that `IconSize32x32.Width == 32`. Pure trivia.
- `tray/windows_compatibility_test.go:431-463` `TestManualWindowsVersions` — 30
  consecutive `t.Log` calls listing things a human should try. It is documentation
  compiled as a test; it can never fail.
- `tray/tray_test.go` (190 lines) — every test constructs
  `NewTrayManager(&application.App{}, &application.WebviewWindow{})` with zero-value
  structs and then asserts that the *struct fields it just set* are what it set
  (`t.manager.app == app`). It tests the constructor's assignment statements. No test
  touches `Initialize()`, the icon, or the menu — i.e. the code that panicked in PR #2
  has no coverage at all.

**Important behaviour with no coverage:**
- `MoveInstallation` for regions with ≥3 entries — the single call site
  (`config/models_test.go:40`) uses a 2-element region, which is exactly the branch
  the hack short-circuits. This is the direct cause of Bug 1 surviving 69 commits.
- `App.OnShutdown` — no test. Bug 2 (empty-config overwrite) and Bug 3
  (context-kills-children) both live there.
- `TrayManager.Initialize()` — no test on any platform.
- The interaction between `SettingsManager` and `ConfigManager` over `settings.json`
  — no test writes with one and reads with the other, which is why Bug 5 is invisible.
- `-race` is never run (`.github/workflows/pr-build.yml:52-60`), so Bug 8 is invisible.

**Test isolation is broken.** All config/settings tests resolve paths through the
process-global `APPDATA` env var (`config/config.go:196-202`) rather than an injected
root. Running the packages together shares one `%APPDATA%/MapleLauncher` directory
across parallel `go test` processes. Reproduced:

```
$ export APPDATA=$(mktemp -d)
$ go test ./config/ ./launcher/ ./icons/ ./tray/ ./validation/ -count=1
--- FAIL: TestConfigurationPersistenceAndUpdatesIntegration/End-to-End_Configuration_Lifecycle
    integration_test.go:236: Backup file was not created
    integration_test.go:248: Failed to recover from backup: config migration failed and
        recovery failed: no backup file available (original error: failed to parse
        config file as legacy or versioned format: invalid character 'i' ...)
FAIL  github.com/Chronicle20/atlas-tray/config

$ go test ./config/ -count=1        # same seed, package alone
ok    github.com/Chronicle20/atlas-tray/config
```

This is precisely why `test.sh` exists ("runs tests individually to avoid parallel
test issues") and why CI runs six sequential `go test` invocations. Both are
workarounds for non-hermetic tests, not fixes. It also means that **running the test
suite on a developer's real machine writes to their real
`%APPDATA%\MapleLauncher\config.json` and `settings.json`.** The correct fix is to
make the settings/config root an injectable field on `ConfigManager` /
`SettingsManager` rather than a package-level env lookup.

**The three shell/batch scripts:**
- `test.sh` (25 lines) — scaffolding. It is `go test` six times with `echo`s, missing
  `-tags=dev`, and therefore broken on a clean checkout (Bug 10). It duplicates
  `pr-build.yml` and will drift from it. Zero verification value beyond `go test`.
- `test_first_run_integration.sh` (109 lines) — **real verification, but dead.** It
  builds a temp `APPDATA`, runs `./bin/atlas-tray` for 5 s, and checks that
  `MapleLauncher/`, `settings.json` and `config.json` were created. That is a genuine
  end-to-end first-run check. However: it is not invoked by any CI workflow (grep of
  `.github/workflows/` finds no reference), it expects a Linux binary at
  `./bin/atlas-tray` for a Windows-only app, and its final section prints six
  `✓ verified` claims unconditionally regardless of whether the checks above passed
  (`test_first_run_integration.sh:100-109` — the earlier checks use `echo "✗ ..."`
  and never set an exit code). So it always exits 0 and always prints success.
- `test_windows_compatibility.bat` (184 lines) — scaffolding wrapping
  `tray/windows_compatibility_test.go`, which in turn is a `t.Skip` on non-Windows
  and, on Windows, calls `application.New()` + `app.Window.NewWithOptions()` inside
  `go test` without a message loop (`windows_compatibility_test.go:81-116`). Whether
  that even works is itself unverified. Not invoked by CI. Its most useful half is
  `TestManualWindowsVersions`' checklist, which belongs in a markdown file.

Overall: strip the trivia and the compile-checks-as-tests and roughly 2,000 of the
3,500 lines are doing real work — but they are concentrated on the config/migration
and launcher-process layers and are absent exactly where the four Critical bugs live.

---

## Manual Windows Verification Checklist

Nothing below could be verified on Linux. Every item is a hard gate.

**Tray (the PR #2 regression surface)**
1. App starts with no window and a visible tray icon; the icon is the embedded
   `tray/icon.ico` and is not pixelated at 100/125/150/200% DPI.
2. `Initialize()` does not panic on Windows 10 and Windows 11. Deliberately corrupt
   `tray/icon.ico` and confirm the app degrades (falls back to `mainWindow.Show()`)
   rather than crashing — this currently will **not** work (Bug 7).
3. Left-click the tray icon → window appears. Left-click again while visible →
   confirm whether hiding it is acceptable (spec says show-only, Bug in 2.1b).
4. Right-click → menu shows exactly `Open Launcher`, separator, `Exit`.
   `Open Launcher` shows and focuses the window. `Exit` terminates the process **and
   removes the tray icon** (no ghost icon left in the notification area).
5. Tooltip reads "MapleStory Launcher" on hover.

**Window state / close behaviour**
6. Move and resize the window, wait >500 ms, quit via tray `Exit`, restart —
   position and size must be restored. Then inspect
   `%APPDATA%\MapleLauncher\settings.json` and confirm it is in **one** consistent
   format across several restarts (Bug 5).
7. Click the window's X button. Expected per spec: window hides, process keeps
   running, tray icon remains. **Verify explicitly** — Bug 6 predicts the app either
   fully exits or leaves an orphan.
8. Set `"minimizeToTrayOnClose": false` in `settings.json` by hand, restart, click X
   → app should exit. There is no automated test for this path.

**Launching**
9. Launch a real MapleStory client. Confirm it starts, with the working directory set
   to the executable's folder.
10. Launch the same version twice, and two different versions, concurrently. Confirm
    all four processes coexist.
11. **With games running, choose `Exit` from the tray menu.** Bug 3 predicts all
    running games are killed. This must be confirmed and fixed.
12. Point an entry at a non-existent path and launch → an error toast must appear with
    a usable message.
13. Test args with Windows-style quoting: `-user "John Smith" -flag`, and an argument
    containing an apostrophe (`Bob's`). The latter is predicted to fail (Minor bug).

**Icons**
14. Add an entry with no custom icon → confirm what is displayed (predicted: an "MS"
    text badge, not the executable's icon).
15. Upload a PNG custom icon → confirm whether it renders (predicted: it does not,
    Bug 4). Check `%TEMP%\atlas-tray\custom-icons\` for the saved file.

**Reordering / regions**
16. Create a region with 4+ entries. Drag entry 1 down one slot → predicted no-op
    (Bug 1). Drag entry 1 to the bottom → predicted to land second-from-bottom.
    Drag entry 4 up to position 1 → predicted correct.
17. Reorder, then quit and restart → order must persist.
18. Delete the last entry in a region → the region header must disappear.
19. Rename a region; then try renaming with only a case change (predicted silent
    no-op, Minor bug).

**Config resilience**
20. Hand-corrupt `config.json`, start the app, then quit normally. **Verify whether
    the original entries survive** — Bug 2 predicts both `config.json` and
    `config.json.backup` are destroyed.
21. Delete `settings.json` and `config.json` entirely and start clean — first-run
    defaults must be created.

---

## Merge Recommendation

**Do not merge.** Request changes.

This is not a "polish it later" call. Three of the four Critical findings are silent:
the reorder bug makes a headline feature look like a UI glitch rather than a
data bug, the config-overwrite bug destroys user data with no dialog and no log the
user can see (production builds discard logs entirely, `build_production.go:12`), and
the shutdown-kills-children bug is the opposite of what its own comment asserts. None
of them would be found by the existing test suite, and CI is green today.

**Must fix before merge:**
1. Bug 1 — `config/models.go:121-163`. Delete the `len == 2` special case and the
   `adjustedTo--`; implement `arrayMove` semantics. Add a table test covering every
   `(from, to)` for n = 2..5 against a reference implementation.
2. Bug 2 — `app.go:100-107` / `config/config.go:299`. Do not `SaveConfig()` on
   shutdown if the load failed; do not overwrite `.backup` with unparseable data.
   Surface load failures to the user in the UI, not just to `log`.
3. Bug 3 — `launcher/manager.go:173`. Stop binding child processes to a context that
   is cancelled at shutdown, or make the kill-on-exit behaviour deliberate and
   documented.
4. Bug 4 — either implement real PE icon extraction behind a `_windows.go` build tag
   and wire `GetInstallationIconPath` into `InstallationItem.tsx`, or descope §2.2's
   icon requirement explicitly in the issue. Shipping an icon-upload flow that
   produces no visible icon is worse than shipping no icon feature.
5. Bug 5 — collapse `SettingsManager` and `ConfigManager`'s settings half into one
   owner of `settings.json`.
6. Bug 6 — register a real `WindowClosing` hook in `main.go` that consumes
   `HandleWindowClose()`, and verify item 7 of the Windows checklist by hand.
7. Bug 7 — add `recover()` to `TrayManager.Initialize()` so `main.go:64`'s fallback
   is reachable. Given the PR #2 history this is cheap insurance.
8. Bug 10 — track `frontend/dist/placeholder.json`, and add `-tags=dev` to `test.sh`.

**Should fix before merge (or file as follow-ups with owners):**
- Bug 8 — add `-race` to the CI test step and fix what it reports.
- Bug 9 — remove or correct the `Signal(0)` liveness probe.
- Make config/settings paths injectable so tests are hermetic and stop writing to the
  developer's real `%APPDATA%`.
- Implement §2.3.2 region editing, or descope it in the issue.
- Delete `RepairConfig` and `monitorProcess`, or wire them up.

**Reasonable to defer:** the unused binding surface, the O(n²) sort, the
argument-parser apostrophe handling, the 100 ms launch stall, and the trivia tests.

I would revisit after fixes 1–8 land with tests, and after a human has walked the
21-item Windows checklist above — because the four highest-value verifications
(tray survives init, close minimises, games survive Exit, icons render) are all
things this environment structurally cannot check.
