# Wails Binding Surface

Methods on the `App` struct in `app.go` are the application's only public API.
Wails generates TypeScript for them into
`frontend/bindings/github.com/Chronicle20/atlas-tray/`.

## Rules for a bound method

**Keep it thin.** A bound method resolves arguments, delegates to a manager,
and maps the result. Business logic belongs in the owning package.

```go
// Good — orchestration only.
func (a *App) LaunchInstallation(region string, index int) (string, error) {
    if a.installationManager == nil {
        return "", fmt.Errorf("launcher not initialized")
    }
    return a.installationManager.LaunchInstallation(region, index)
}
```

**Nil-check every manager.** Startup is tolerant of failure, so a manager may
legitimately be nil when the frontend calls in. Return a usable zero value:

```go
func (a *App) GetConfig() config.Config {
    if a.configManager == nil {
        return make(config.Config)   // not nil — the frontend iterates this
    }
    return a.configManager.GetConfig()
}
```

Returning an empty map rather than nil matters: the generated TypeScript types
it as an object, and the frontend iterates it without a guard.

**Use marshallable signatures.** Stick to strings, numbers, bools, slices,
maps, and structs with JSON tags. No channels, no functions, no `interface{}`,
no `context.Context` in the parameter list (Wails injects context separately
via the service lifecycle hooks).

**Return `error` for anything that can fail.** The frontend surfaces errors as
toasts, so the error string is user-facing. Write it accordingly:

```go
// The user will read this.
return fmt.Errorf("executable not found: %s", installation.Path)
```

Avoid leaking Go internals ("invalid memory address", raw syscall numbers) into
returned errors. Wrap with `%w` internally for debugging, but make the outermost
message something a person can act on.

## Lifecycle hooks

`OnStartup(ctx, options) error` and `OnShutdown(ctx) error` are Wails service
hooks, not bound methods. `OnStartup` stores the context on the struct and
loads state; it should log and continue on recoverable failures rather than
returning an error, because returning an error aborts application startup and
the user sees nothing at all.

`OnShutdown` is the last chance to persist. It must be defensive — every
manager it touches may be nil, and it must not block indefinitely.

## Events

The frontend subscribes to Wails runtime events (`common:WindowClosing`,
`common:WindowDidShow`, `common:WindowDidHide`) and calls back into bound
methods to persist state. When adding a new piece of window state, wire it the
same way: an event listener on the frontend calling a small bound setter, not a
polling loop on either side.

## Regenerating

```bash
wails3 generate bindings
```

Run this and commit the output whenever you:

- add, remove, or rename a bound method
- change a bound method's parameters or return types
- change any struct reachable from a bound signature (e.g. `config.Installation`)

A stale binding compiles cleanly on both sides and fails only at runtime, often
as a silently undefined function. Treat regeneration as part of the change, not
a follow-up.
