# Backend Audit — task-004-theme-and-cursor-affordances

- **Scope:** root `main` package (`app.go`, `main.go`, `theme_windows.go`, `theme_other.go`, `theme_test.go`, `app_test.go`), `config`, `validation`
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-10
- **Host:** Linux/WSL (Windows-tagged code NOT executed)
- **Build:** PASS (`GOOS=windows go build ./...` clean; native `go build ./...` blocked — no `pkg-config`)
- **Tests:** 4 packages pass (`config`, `validation`, `launcher`, `icons`); root `main` package tests blocked natively, executed via a sanctioned scratch copy
- **Overall:** PASS (5 non-blocking WARN findings, 0 FAIL)

## Build & Test Results

```
$ GOOS=windows go build ./...
(no output — clean)

$ GOOS=windows go vet -tags=dev ./...
(no output — clean; this is the only local type-check of theme_windows.go,
 app_test.go and theme_test.go under the windows build)

$ go test -tags=dev -race -p 1 ./config/ ./validation/ ./launcher/ ./icons/ -count=1
ok  	github.com/Chronicle20/atlas-tray/config	1.178s
ok  	github.com/Chronicle20/atlas-tray/validation	1.014s
ok  	github.com/Chronicle20/atlas-tray/launcher	15.750s
ok  	github.com/Chronicle20/atlas-tray/icons	1.040s

$ gofmt -l .            → no output
$ gofmt -s -l . | grep -v frontend | grep -v vendor  → no output   (CI's exact form, pr-build.yml:144)
$ go mod tidy           → go.mod and go.sum unchanged (CI runs `go mod tidy && go mod verify`, pr-build.yml:57)
```

Notes on the parallel run. An unqualified `go test ... ./config/ ./validation/ ./launcher/ ./icons/` (default `-p`)
reported `TestConfigManagerConcurrentAccess` failing at `concurrency_test.go:86,99`. Two separate
non-code causes were isolated:

1. A concurrent process on this host deleted `$TMPDIR` (`/var/tmp/atlas/scratch`) mid-run, producing
   `stat ...: no such file or directory` across ~28 tests including untouched pre-existing ones.
2. The tracked, pre-existing `TestConfigManagerConcurrentAccess` flake under concurrent multi-package load.

Under `-p 1` — the way CI invokes it — all four packages are green, as shown above. Neither cause is
attributable to this branch, and no new test on this branch appeared in the second parallel failure set.

Root `main` package: `go build ./...` and `go test -tags=dev .` cannot run natively (`exec: "pkg-config":
executable file not found in $PATH`, inside wails3 `internal/operatingsystem` and
`internal/assetserver/webview`). Recorded as **blocked**, not failed, per the controller ruling. The two
new main-package tests were executed by copying `theme_other.go`, `theme_test.go` and a verbatim copy of
`resolveThemeForStartup` (main.go:175-186) into a scratch module outside the worktree:

```
=== RUN   TestOSPrefersDarkThemeStub
--- PASS: TestOSPrefersDarkThemeStub (0.00s)
=== RUN   TestResolveThemeForStartup
--- PASS: TestResolveThemeForStartup (0.00s)
ok  	scratchmain	0.002s
```

Three mutations were applied to that scratch copy to confirm the tests discriminate:

| Mutation | Result |
|----------|--------|
| `resolveThemeForStartup` system branch ignores `known` | FAIL `theme_test.go:53: resolveThemeForStartup(system) ... = "dark", want "light"` |
| `default:` branch returns `ThemeDark` | FAIL `theme_test.go:37` and `theme_test.go:46` |
| `theme_other.go` stub returns `known = true` | FAIL `theme_test.go:24: ... the stub must report unknown` |

`app_test.go`'s three new tests were **not** executed — they construct a Wails `App` and the package does
not build natively. They type-check under `GOOS=windows go vet -tags=dev ./...` and nothing more.

## Checklist Results

### main (root package: app.go, main.go, theme_windows.go, theme_other.go)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01 | Windows-only code is build-tagged | PASS | `theme_windows.go:1` `//go:build windows`; the only win32 import in the branch is `golang.org/x/sys/windows/registry` at `theme_windows.go:5`, inside that tagged file. No win32 import appears in `theme_other.go`, `main.go` or `app.go`. |
| GO-02 | Non-Windows stub exists | PASS | `theme_other.go:1` `//go:build !windows`, same package `main` (`theme_other.go:3`), mirroring the existing `console_windows.go:1` / `console_other.go:1` pair. |
| GO-03 | Stub signatures match | PASS | `theme_windows.go:22` `func osPrefersDarkTheme() (dark bool, known bool)` vs `theme_other.go:8` `func osPrefersDarkTheme() (dark bool, known bool)` — identical, including named results. |
| GO-04 | Stubs return errors, not fake success | PASS | `theme_other.go:9` returns `false, false`. The signature carries no `error`; the "unknown" channel is `known`, and the stub sets it to `false` rather than claiming a determined light preference. The sole caller honours it (`main.go:180` `if dark, known := osPrefersDarkTheme(); known && dark`), proven by mutation MUT1 above. |
| GO-05 | No runtime OS check where a tag belongs | PASS | `grep runtime.GOOS` over the branch returns only `theme_test.go:17` and `theme_test.go:49`. Neither guards a platform API call: `theme_test.go:15` calls `osPrefersDarkTheme()` unconditionally and the `GOOS` branches only scope *assertions* to the platform whose stub behaviour is fixed. No production file added a `runtime.GOOS` check. |
| GO-B1 | Bound methods nil-check their manager | PASS | `app.go:221-223` — `SetTheme` guards `a.settingsManager == nil` before `a.settingsManager.SetTheme` at `app.go:227`. |
| GO-B2 | Getters return usable zero values | N/A | No new bound getter. The pre-existing `GetSettings` returns `config.DefaultSettings()` on a nil manager (`app.go:152-154`), which now carries `Theme: ThemeLight` (`config/models.go:115`) — so the new field is never an empty string across that path. |
| GO-B3 | No business logic in `app.go` | PASS | `app.go:221-227` is nil-check + `log.Printf` + `return a.settingsManager.SetTheme(theme)`. The accepted-value check lives in `config/settings.go:203-205`, not in `app.go`. |
| GO-B4 | Signatures are marshallable | PASS | `app.go:220` `func (a *App) SetTheme(theme string) error` — one string in, `error` out. |
| GO-B5 | Bound signature changes are frontend-consistent | PASS | `frontend/src/hooks/use-theme.ts:3` imports `{ GetSettings, SetTheme }`; `use-theme.ts:162` calls `await SetTheme(next)` with a single string. Matches `app.go:220`. `frontend/bindings/` absent from the diff is not a finding (gitignored build output). |
| GO-B6 | Errors are user-readable | PASS | The only error `SetTheme` can return is `config/settings.go:204`: `invalid theme %q: must be light, dark, or system` — actionable prose naming the accepted values, no Go internals, no syscall text. |
| GO-B7 | `ServiceStartup` degrades rather than aborts | PASS | Untouched by this branch; `app.go:63-68` still logs and continues on a settings-load failure. The theme work adds no new error return to startup: `main.go:75` reads `appService.settingsManager.GetTheme()`, which cannot fail (`config/settings.go:190-195`) and is safe even after a failed `Load()` because `NewSettingsManager` seeds `DefaultSettings()` at `config/settings.go:24`. |
| GO-B8 | `ServiceShutdown` is defensive | PASS | Untouched; `app.go:120,129` still nil-check each manager. The theme change adds nothing to the shutdown path — `SetTheme` persists immediately (`config/settings.go:211`). |
| GO-G1 | Errors wrapped with `%w` | PASS | No new wrapping site. `app.go:227` returns the manager's error unmodified (correct pass-through, not a re-wrap that would bury the message); `theme_windows.go:28-36` deliberately converts registry errors to `known = false` rather than propagating — see GO-DEF below. |
| GO-G2 | No panic reachable from a callback | PASS | The branch adds no goroutine and no callback. `main.go:74-77` runs on the main goroutine before window creation; `application.NewRGB` takes three `uint8`-range ints. `theme_windows.go:31` `defer key.Close()` is guarded by the `err != nil` return at `theme_windows.go:28-30`, so no nil handle is dereferenced. |
| GO-G3 | Tray init failure is non-fatal | PASS | Untouched; `main.go:98` logs the warning and `main.go:109-115` shows the window as the fallback branch. |
| GO-G4 | Table-driven tests added | WARN | `theme_test.go:35-55` (`TestResolveThemeForStartup`) is four sequential `if` assertions, not a `tests := []struct{...}` + `t.Run` table. Same for `theme_test.go:14-29`. The guideline states table-driven is the default (testing-guide.md). Non-blocking: coverage is complete and mutation-verified. |
| GO-G5 | Filesystem tests use `t.TempDir()` | WARN | `app_test.go:93` and `app_test.go:121` use `os.MkdirTemp("", ...)` + `defer os.RemoveAll` instead of `t.TempDir()`, which testing-guide.md names explicitly. The isolation *criterion* is met (no fixed path; `APPDATA` redirected at `app_test.go:102,129`), and it matches the surrounding file's convention. Secondary nit: `defer os.Setenv("APPDATA", originalAppData)` (`app_test.go:101`) restores an unset `APPDATA` as empty-string rather than unsetting it. |
| GO-15 | No isolation-only tests | PASS | The new main-package tests were run in the scratch module and pass; see the parallel-run analysis above — no new test appeared in the residual parallel failure set. |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l .` and CI's `gofmt -s -l . \| grep -v frontend \| grep -v vendor` both produce no output. |
| GO-DEF | Characteristic defect class: swallowed error surviving as a plausible zero value | PASS | `theme_windows.go:28-30` (key open fails) and `theme_windows.go:34-36` (value read fails, including a wrong REG type) both return `false, false` — i.e. `known == false`, not a silent `dark == false` that reads as a determined light preference. `theme_windows.go:38` returns `value == 0, true` only on a successful typed read. The single caller at `main.go:180` requires `known && dark`, so an undetermined preference can never be written to disk or rendered as dark. Note the residual shape: a *future* caller that ignores `known` would silently get light — there is currently exactly one caller. |

### config

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-C1 | Schema change bumps the version constant | WARN | The on-disk shape of `settings.json` did change — `Settings.Theme` with JSON tag `theme` at `config/models.go:99` — while `CurrentSettingsVersion` stays `1` at `config/models.go:11`. This is the documented owner's decision (`docs/tasks/task-004-theme-and-cursor-affordances/prd.md:261-269`, `plan.md:16`, `context.md:69-70`), not an oversight. It is also defensible on the merits: the field is purely additive, an older build's `encoding/json` ignores the unknown key, and bumping to `2` would make an older build reject the file outright via the unsupported-future-version path (`config/migration_test.go:386`). Recorded as WARN rather than FAIL because the deviation is deliberate, documented, and compensated (see GO-C2/GO-C3). |
| GO-C2 | Migration step added | N/A | No version bump, so there is no version pair to migrate between. The compensating mechanism is the unconditional coercion at `config/settings.go:72` `sm.settings.Theme = NormalizeTheme(sm.settings.Theme)`, placed after the migration result is assigned (`config/settings.go:56`) and before the first-run save (`config/settings.go:75-77`), so it runs on every load path including a legacy flat file. |
| GO-C3 | Migration is tested from a fixture | PASS | Two fixture-based tests write an old-shape `settings.json` byte-for-byte and assert the loaded result: `config/settings_test.go:270-276` writes a versioned file with **no** `theme` key and asserts `GetTheme() == ThemeLight` at `config/settings_test.go:286-288`; `config/settings_test.go:308-313` writes `"theme":"blue"` and asserts the same at `config/settings_test.go:324-326`. Both also assert `Load()` returns **no** error (`config/settings_test.go:281`, `:319`) — the discriminating half, since the value assertion alone would pass if `Load` started failing outright. |
| GO-C4 | Load does not overwrite unparseable config | PASS | The coercion is in-memory only: `config/settings.go:72` mutates `sm.settings` and the function returns at `config/settings.go:79` without saving whenever the file already exists (`config/settings.go:75-77` saves only when `!settingsFileExists`, computed before the read at `config/settings.go:43-44`). A hand-edited `"theme":"blue"` is not truncated on load; it is normalised in memory and only rewritten by a later explicit write, which is exactly how `ConfigPath` already behaves (`config/settings.go:59-65`). No new empty-save path was introduced. |
| GO-C5 | Directory created before write | PASS | Unchanged and still present on both new-write paths: `config/settings.go:39` in `Load` and `config/settings.go:102` in `saveLocked`, which is what `SetTheme` reaches via `config/settings.go:211`. |
| GO-C6 | User mutations persist immediately | PASS | `config/settings.go:211` `return sm.saveLocked()` — `SetTheme` writes to disk inside the same call, not at shutdown. Proven by `config/settings_test.go:345-357`, which reloads through a **fresh** `SettingsManager` and asserts the persisted value. |
| GO-C7 | Emptied region is deleted | N/A | No region or installation logic touched on this branch. |
| GO-C8 | Region order alphabetical, installation order preserved | N/A | No `Config` map mutation added; the change is confined to `Settings`. |
| GO-C9 | Index methods bounds-check | N/A | No index-taking method added. |
| GO-V2 | Config from disk validated on load | PASS | `config/settings.go:72` runs every value read from disk through `NormalizeTheme` (`config/models.go:44-49`), which delegates to the single accepted-value predicate `IsValidTheme` (`config/models.go:27-34`). Anything not exactly `light`/`dark`/`system` — including `""`, `"blue"`, `"LIGHT"` and `" light"` — becomes `ThemeLight`, asserted at `config/models_test.go:398-414`. |
| GO-V3 | Validation accumulates errors | N/A for this package | `SettingsManager.SetTheme` is a manager, not a validator; it correctly returns a single error (`config/settings.go:204`). See the `validation` table. |
| GO-CS4 | Accepted values exist in exactly one place | PASS | `grep --include='*.go' '"light"\|"dark"\|"system"'` over the whole repo finds the string literals as *values* only at `config/models.go:20-22`. Every other occurrence is either a doc comment (`app.go:215-216`, `main.go:173`, `config/settings.go:70,189`, `theme_other.go:6`) or a test's expected-value table (`config/models_test.go:400-402,423-425`). `config/settings.go:198`, `validation/validation.go:493` and `main.go:175-185` all route through `config.IsValidTheme` / the `Theme*` constants. |
| GO-CS4b | `config` never imports `validation` | PASS | `grep -rn "atlas-tray/validation" config/` returns nothing. The dependency runs the other way: `validation/validation.go:493` imports and calls `config.IsValidTheme`, which is why the constants live in `config/models.go:19-23` (documented in the comment at `config/models.go:14-18`). |
| GO-G1 | Errors wrapped with `%w` | PASS | `config/settings.go:204` is an originating error, not a wrap, so `%w` does not apply; the surrounding pre-existing wraps at `config/settings.go:98,103,109` are unchanged. |
| GO-G4 | Table-driven tests added | PARTIAL / WARN | `config/models_test.go:416-437` (`TestNormalizeTheme`) is a proper `tests := []struct{...}` + `t.Run` table. `config/models_test.go:395-414` (`TestIsValidTheme`) is a table **without** `t.Run`, so a failure reports no subtest name. `config/settings_test.go:256,295,329,360` are four separate functions each repeating ~15 lines of temp-dir + `APPDATA` setup rather than one table. Non-blocking. |
| GO-G5 | Filesystem tests use `t.TempDir()` | WARN | `config/settings_test.go:256,295,329,360` use `os.MkdirTemp("", ...)` rather than `t.TempDir()` (testing-guide.md names `t.TempDir()` explicitly). Isolation criterion is still met — every path is under a fresh temp dir and `APPDATA` is redirected (`config/settings_test.go:265`, `:304`, `:338`, `:369`) so no real `%APPDATA%` write occurs — and it matches the file's existing convention. |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l .` → no output. |

### validation

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-V1 | Frontend input validated before use | PASS | The frontend's only theme write path is `SetTheme`. `app.go:227` → `config/settings.go:203-205`, which rejects before taking the write lock, so a bad value cannot reach `saveLocked` at `config/settings.go:211`. Asserted end-to-end at `config/settings_test.go:379-381` (error returned) and `config/settings_test.go:386-388` (previous value intact — the half that would catch an implementation that errors *after* mutating). |
| GO-V3 | Validation accumulates errors | PASS | `validation/validation.go:492-496` — `validateTheme` calls `result.AddError(...)` and returns; it does not return early from `ValidateSettings`. It is invoked at `validation/validation.go:450`, after `validateConfigPath` (`:444`) and `validateWindowSettings` (`:447`) have already run, so all three accumulate into the same `ValidationResult` returned at `validation/validation.go:452`. |
| GO-V4 | Arguments parsed, not shelled | N/A | No `exec.Command` and no launch path touched on this branch. |
| GO-V5 | Launch errors are typed | N/A | No launch failure path touched. |
| GO-V6 | No orphaned processes | N/A | No process tracking touched. |
| GO-B6 | Errors are user-readable | PASS | `validation/validation.go:494`: `"Theme must be one of: light, dark, system"` with code `INVALID_THEME` — prose a user can act on. |
| GO-G4 | Table-driven tests added | WARN | `validation/validation_test.go:728-767` iterates two `[]string` slices rather than a `tests := []struct{...}` table with `t.Run`. It does cover both directions (accepted values must **not** produce `INVALID_THEME`; `""`, `"blue"`, `"LIGHT"` must). Non-blocking. |
| GO-G5 | Filesystem tests use `t.TempDir()` | WARN | `validation/validation_test.go:729` uses `os.MkdirTemp`; the temp dir is only used to build a path string, nothing is written. No fixed path, no real `%APPDATA%` write. |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l .` → no output. |

### go.mod

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-MOD | Direct dependency promotion is tidy-stable | PASS | `golang.org/x/sys v0.31.0` moved from the indirect block to the direct `require` block, matching the new import at `theme_windows.go:5`. `go mod tidy` leaves `go.mod` and `go.sum` byte-identical (verified, then restored — working tree confirmed clean via `git status --short`). CI runs `go mod tidy && go mod verify` (`.github/workflows/pr-build.yml:57`), so this would have been a CI failure had it been wrong. |

## Unverifiable on This Host

Everything below is static analysis plus a `GOOS=windows` type-check. None of it executed.

- **`theme_windows.go` registry read.** `osPrefersDarkTheme` (`theme_windows.go:22-39`) has never run. That `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize\AppsUseLightTheme` exists, is a `REG_DWORD`, and uses `0 = dark / 1 = light` is asserted only by the comment at `theme_windows.go:10-11`. Verification requires running on Windows with the personalisation setting toggled both ways, plus a machine where the key is absent (the `known == false` path). `theme_test.go:17-20` deliberately asserts nothing on Windows, so CI on `windows-latest` proves only that the call does not panic — it does not prove the polarity is right. **A reversed polarity (`value == 0` vs `value == 1`) would pass every test that exists, on every platform.** This is the single highest-value item for `manual-verification.md`.
- **Native window background colour.** `main.go:90` `BackgroundColour: backgroundColour` and the RGB choice `application.NewRGB(10, 10, 11)` at `main.go:76` are unverified. Whether that value actually matches the `--background` token, and whether it suppresses the white flash before WebView2 paints (FR-12/NFR-2), requires launching the app on Windows in both themes.
- **`app_test.go`'s three new tests** (`app_test.go:93`, `:120`, `:155`) did not compile-and-run on this host — the root package needs `pkg-config`. They type-check under `GOOS=windows go vet` and nothing more. Their assertions look sound on inspection but are unproven by execution here.
- **The `known == true` branch of `resolveThemeForStartup`** (`main.go:177-179`) is unreachable on Linux because the stub always reports unknown, and `theme_test.go:49` scopes its `system` assertion to non-Windows for exactly that reason. The dark-preference startup path has therefore never been exercised anywhere.

## Summary

### Blocking (must fix)

None. No FAIL findings. No GO-0* platform check failed.

### Non-Blocking (should fix)

- **GO-C1** — `settings.json` gained a `theme` key (`config/models.go:99`) without bumping `CurrentSettingsVersion` (`config/models.go:11`). Documented owner decision (`prd.md:261-269`) and technically defensible (additive field; a bump would make older builds reject the file). Compensated by the load-time coercion at `config/settings.go:72`, which is fixture-tested at `config/settings_test.go:268,307`. Flagged so the deviation stays visible, not because the file is at risk.
- **GO-B1 (shape)** — `app.go:221-223` returns `nil` when `settingsManager` is nil, reporting success for a write that never happened. This matches the established convention at `app.go:187-188`, `:197-198`, `:207-208` and is explicitly documented at `app.go:215-220`, so changing it here alone would be inconsistent. Worth revisiting repo-wide rather than on this branch.
- **Dead validator path** — `validateTheme` (`validation/validation.go:492`) is reachable in production only through the bound `App.ValidateSettings` (`app.go:574-577`), which has **no** frontend call site (`grep ValidateSettings frontend/src/` → nothing); startup instead uses `config`'s own `SettingsManager.ValidateSettings` (`app.go:71` → `config/settings.go:223-260`), which does not check theme. The new validator is exercised only by tests today. It also silently changed the bound method's output for any `config.Settings` literal without a `Theme` — the pre-existing valid-case fixture had to be amended at `validation/validation_test.go:497` to keep passing.
- **GO-G4** — `config/models_test.go:395` (table without `t.Run`), `validation/validation_test.go:728` (slice loops), `theme_test.go:14,35` (sequential `if`s), and the four near-duplicate functions at `config/settings_test.go:256,295,329,360` depart from the table-driven default in testing-guide.md.
- **GO-G5** — New filesystem tests use `os.MkdirTemp` + `defer os.RemoveAll` rather than `t.TempDir()` (`config/settings_test.go:256,295,329,360`; `app_test.go:93,121`; `validation/validation_test.go:729`). Isolation is still achieved, and it matches surrounding convention. Minor: `defer os.Setenv("APPDATA", original)` restores an originally-unset `APPDATA` as empty-string instead of unsetting it (`config/settings_test.go:265`, `app_test.go:101`).

### What the tests actually prove

Mutation-tested and confirmed discriminating: `resolveThemeForStartup`'s `known` handling, its `default` branch,
and the `theme_other.go` stub contract (three mutations, three failures — see the table above). Reasoned-but-not-
mutated: the `config` coercion tests are discriminating because removing `config/settings.go:72` leaves `Theme`
as `""` and `"blue"` respectively, both of which the assertions at `config/settings_test.go:287` and `:323` reject.
The `SetTheme` rejection tests carry the "previous value unchanged" second assertion
(`config/settings_test.go:386-388`, `app_test.go:145-147`) that catches a mutate-then-error implementation.
