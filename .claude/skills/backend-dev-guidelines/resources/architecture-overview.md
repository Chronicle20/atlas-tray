# Architecture Overview

## Shape of the application

atlas-tray is one Windows executable. It starts hidden in the system tray,
shows a webview window on demand, and launches other executables as child
processes. There is no server, no database, and no network I/O.

```
main.go
  ├─ NewApp()                     → App with settings + config managers
  ├─ settingsManager.Load()       → window geometry needed before window exists
  ├─ createAppWithBuildOptions()  → Wails application (build-tag dependent)
  ├─ app.Window.NewWithOptions()  → main webview window
  ├─ tray.NewTrayManager(...)     → system tray; failure falls back to showing window
  └─ app.Run()                    → blocks
```

The startup order is load-bearing. Settings must load before the window is
created, because saved geometry is passed into the window options. The tray is
initialized after the window because it holds a reference to it.

## Layers

**`main.go` — wiring.** Constructs the app service, window, and tray, connects
callbacks between them, and runs. It tolerates failure at every step: settings
that fail to load fall back to defaults, and a tray that fails to initialize
falls back to showing the window so the user is never left with an invisible,
unreachable application.

**`app.go` — binding surface.** The `App` struct holds the managers and exposes
methods to the frontend. `ServiceStartup` loads and validates settings and config,
then constructs the `InstallationManager` from the loaded config. `ServiceShutdown`
saves settings and config, cleans up the tray, and shuts down tracked
processes. Every bound method nil-checks its manager and returns a sensible
zero value rather than panicking.

**Packages — the work.** `config`, `launcher`, `tray`, `icons`, and
`validation` each own one concern and do not call into each other's internals.
`launcher` depends on `config` for types and on `icons` for icon resolution;
`validation` depends on `config` only for the types it validates.

## Data flow

```
disk (%APPDATA%/MapleLauncher/settings.json)
  → SettingsManager → window geometry, config path, minimize-to-tray flag

disk (config.json, path from settings)
  → MigrationManager → Config (map[region][]Installation)
  → InstallationManager
  → bound methods → frontend
```

Writes flow back the same way: the frontend calls a bound method, `app.go`
delegates to the owning manager, the manager mutates in-memory state and
persists. Reordering and edits persist immediately rather than waiting for
shutdown, because the app may be killed from the tray or by the OS.

## Domain model

`Config` is `map[string][]Installation` — region name to an ordered list of
installations. The ordering within a region is user-controlled (drag and drop)
and therefore meaningful; never sort it. Region names, by contrast, are always
presented alphabetically. A region with no remaining installations is deleted
rather than kept as an empty key.

`Installation` is `{Name, Path, Icon?, Args?}` — a user-defined label, a full
path to an executable, an optional custom PNG icon path, and an optional
command-line argument string that is parsed at launch time.

Both `Config` and `Settings` are persisted inside versioned wrappers
(`ConfigWrapper`, `SettingsWrapper`) carrying a schema version, so that a file
written by an older build can be migrated forward on load.
