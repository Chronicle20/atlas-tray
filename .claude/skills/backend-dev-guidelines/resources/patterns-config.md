# Configuration Persistence & Migration

## Two files, two managers

| File | Location | Manager | Contents |
|------|----------|---------|----------|
| `settings.json` | `%APPDATA%/MapleLauncher/` | `SettingsManager` | window geometry, config path, minimize-to-tray flag |
| `config.json` | path recorded in settings | `ConfigManager` | regions and their installations |

`settings.json` is found at a fixed location; `config.json` is found by reading
`settings.ConfigPath`. This means settings must always load first — a
`ConfigManager` with an empty `configPath` returns
`"config path not set, load settings first"` rather than guessing.

## Versioned wrappers

Neither file stores the domain type directly. Both are wrapped:

```go
type ConfigWrapper struct {
    Version int                       `json:"version"`
    Data    map[string][]Installation `json:"data"`
}
```

`CurrentConfigVersion` and `CurrentSettingsVersion` in `config/models.go` are
the schema versions. When you change the on-disk shape:

1. Bump the relevant constant.
2. Add a migration step in `config/migration.go` from the previous version.
3. Add a test that loads a fixture written at the old version and asserts the
   migrated result.

Never change a field's meaning in place without a version bump. Users have
config files on disk written by every build that ever shipped.

## Loading is a recovery path, not just a read

`LoadConfig` does more than unmarshal:

1. Ensure the containing directory exists (`os.MkdirAll`).
2. Run the file through `MigrationManager.MigrateConfig()`.
3. On migration failure, attempt `recoverFromBackup()`, then retry migration.
4. Validate the result before accepting it.

A parse failure must never end with an empty config silently overwriting the
user's file on the next save. If you cannot read it and cannot recover it,
surface the error and refuse to overwrite.

## Writing

- Create the directory before writing.
- Write through the migration manager's versioned save so the wrapper and
  version constant stay in sync.
- Persist immediately for user-visible mutations (add, edit, delete, reorder,
  rename). The app can be quit from the tray or killed by the OS, so relying on
  `ServiceShutdown` alone loses data.
- Keep the JSON human-readable — indented output is a feature; the requirements
  call for a hand-editable config.

## Mutating `Config`

`Config` is a map type with methods on the value receiver (`AddInstallation`,
`RemoveInstallation`, `UpdateInstallation`, `MoveInstallation`, `RenameRegion`,
`GetRegions`). Because it is a map, these mutate in place — there is no
"immutable model" pattern here, and callers hold the same underlying map.

Invariants these methods maintain, which you must preserve:

- **Removing the last installation deletes the region.** An empty region key
  must not linger.
- **`GetRegions()` returns regions sorted alphabetically.** Presentation order
  for regions is not user-controlled.
- **Installation order within a region is user-controlled and meaningful.**
  `MoveInstallation` implements drag-and-drop reordering. Never sort a region's
  slice.
- **Index-based methods bounds-check and no-op on invalid input.** They do not
  panic and do not return errors; callers validate first if they need to
  distinguish "invalid" from "did nothing".

If you add a mutation, add it as a method on `Config` alongside these, keep the
bounds-checking behavior consistent, and cover the empty-region and
out-of-range cases in tests.

## Validation

The `validation` package is pure and does no I/O. It exposes
`InstallationValidator`, `ConfigValidator`, `SettingsValidator`, and
`InputSanitizer`, each accumulating into a `ValidationResult` of
`ValidationError{Field, Value, Message, Code}` rather than failing on the first
problem — the frontend shows all field errors at once.

Validate on the way in (data from the frontend) and on the way out of load
(data from disk, which may have been hand-edited). Sanitize before persisting;
validate before acting.
