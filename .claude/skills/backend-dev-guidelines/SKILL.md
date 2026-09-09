---
name: backend-dev-guidelines
description: Skill for writing and modifying the Go side of atlas-tray — Wails v3 bound methods, versioned JSON config persistence, Windows process launching, win32 icon extraction, and platform build-tag discipline.
---

# atlas-tray Backend Guidelines

## Purpose

Activate when working on any Go code in this repo. atlas-tray is a single-binary
Windows desktop application, not a service: there is no database, no HTTP API,
no multi-tenancy, and no network I/O. State is a JSON file on the user's disk,
and the "API" is the set of methods bound to the frontend by Wails.

## When to Use

Activate when working on:

- Any `.go` file in the repo
- The `config`, `launcher`, `tray`, `icons`, or `validation` packages
- `app.go` (the Wails binding surface) or `main.go` (application wiring)
- Anything platform-specific, build-tagged, or win32

---

## Quick Start Checklist

- [ ] **GO-1** Windows-only code sits behind a `//go:build windows` file with a non-Windows stub alongside
- [ ] **GO-2** Bound methods on `App` degrade gracefully when a manager is nil — never panic into the frontend
- [ ] **GO-3** Errors are wrapped with `%w` and carry enough context to be shown to a user
- [ ] **GO-4** Config and settings changes go through the versioned wrapper + migration path
- [ ] **GO-5** User input is validated via the `validation` package before it reaches disk or a process
- [ ] **GO-6** Bindings regenerated locally (`wails3 generate bindings`) if a bound signature or bound type changed — they are gitignored, not committed
- [ ] **GO-7** Table-driven tests added for new logic; temp dirs used for anything touching the filesystem
- [ ] **GO-8** `go test -tags=dev ./... -count=1` run and its actual output reported

---

## Standard Implementation Workflow

**MANDATORY for all Go changes.**

1. **Implement** the change in the owning package. Keep the change inside one
   package boundary where possible — `app.go` orchestrates, packages do work.
2. **Check platform tags.** If you touched anything OS-specific, verify both
   the Windows file and its stub still compile in concept. See
   [resources/patterns-windows.md](resources/patterns-windows.md).
3. **Regenerate bindings** if any method on `App` changed shape, or if a type
   reachable from a bound signature changed:
   ```bash
   wails3 generate bindings
   ```
   `frontend/bindings/` is gitignored — the files are build output, regenerated
   by CI and by every developer locally. Do not commit them, and do not treat
   their absence from a diff as a finding. A stale *local* binding is a
   runtime-only failure, so regenerate before you test the frontend.
4. **Run tests before claiming completion**:
   ```bash
   go test -tags=dev ./... -count=1
   ```
   If a package fails only under parallel execution, re-run it alone — CI runs
   packages sequentially for exactly this reason. Fix the flake rather than
   accepting it.
5. **Verify the build**:
   ```bash
   go build ./...
   ```
6. **Report test results** with actual command output, not assumptions.
7. **State what you could not verify.** Tray behavior, window state, and icon
   extraction do not run on a Linux/WSL host. Say so explicitly rather than
   implying full verification.

### Critical Rules

- **Never skip test execution** — running tests is mandatory, not optional.
- **Never claim Windows behavior works** from a Linux host. You can claim it
  compiles and that non-Windows-tagged tests pass. Nothing more.
- **Never change a bound signature without regenerating bindings.**
- **Always use `-tags=dev`** when testing; the default production tags expect
  embedded frontend assets that only exist after a frontend build.
- **Always use `-count=1`** to disable test caching.

---

## Key Principles

1. **The frontend is the only consumer.** Bound methods are a public API for
   one client. Keep signatures simple — Wails must be able to marshal them.
2. **Degrade, don't panic.** This app lives in the tray with no console. A
   panic is invisible to the user and takes the tray icon with it. Log the
   warning, return a default, keep running.
3. **The user's config file is precious.** It is hand-editable and was written
   by an older version of the app. Migrate it, back it up, never truncate it on
   a parse error.
4. **Platform code is quarantined.** Windows APIs never appear in a file that
   Linux compiles.
5. **Validate at the boundary.** Anything arriving from the frontend or from
   the config file on disk is untrusted input.

---

## Package Responsibilities

| Package | Responsibility | Notes |
|---------|----------------|-------|
| `config` | Load/save/migrate `settings.json` and `config.json`, domain types | `Config` is `map[region][]Installation` |
| `launcher` | Launch and track child processes, typed launch errors | Owns process lifecycle and instance counts |
| `tray` | System tray icon, menu, window show/hide | Highest-risk package; Wails v3 API churn lives here |
| `icons` | Extract icons from executables, custom PNG handling | win32-heavy |
| `validation` | Validate and sanitize names, paths, arguments, regions | Pure; no I/O |
| `app.go` | Wails binding surface — thin orchestration only | No business logic |
| `main.go` | Application, window, and tray wiring | Startup order matters |

Business logic does not belong in `app.go`. If a bound method grows past
orchestration, push the logic into the owning package and call it.

---

## Navigation Guide

| Topic | Reference |
|-------|-----------|
| Architecture Overview | [resources/architecture-overview.md](resources/architecture-overview.md) |
| Wails Binding Surface | [resources/patterns-bindings.md](resources/patterns-bindings.md) |
| Config Persistence & Migration | [resources/patterns-config.md](resources/patterns-config.md) |
| Windows & Build Tags | [resources/patterns-windows.md](resources/patterns-windows.md) |
| Testing Conventions | [resources/testing-guide.md](resources/testing-guide.md) |
| Anti-Patterns | [resources/anti-patterns.md](resources/anti-patterns.md) |
