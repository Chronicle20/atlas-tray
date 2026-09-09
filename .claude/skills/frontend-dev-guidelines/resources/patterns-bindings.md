# Calling Go & Wails Events

## Importing bindings

Wails generates one module per Go package under
`frontend/bindings/github.com/Chronicle20/atlas-tray/`. Bound methods come from
`…/app`; domain types come from the package that declares them.

```ts
import {
  GetConfig,
  LaunchInstallation,
  ReorderInstallationsInRegion,
  RenameRegion,
} from '../bindings/github.com/Chronicle20/atlas-tray/app';
import { Config, Installation } from '../bindings/github.com/Chronicle20/atlas-tray/config/models';
```

**`frontend/bindings/` is gitignored build output.** It does not exist in a
fresh clone — run `wails3 generate bindings` from the repo root before your
first `npm run build`, or `tsc` fails with `TS2307: Cannot find module` on
every binding import. Never edit these files by hand; they are regenerated and
your changes will be lost. If a binding looks wrong, the fix is in the Go
signature.

**Never redeclare a bound type.** `Installation`, `Config`, and `WindowState`
come from the generated models. A hand-written duplicate silently drifts from
the Go struct the first time someone adds a field.

## Every call is async and can fail

Bound functions return promises and reject when the Go side returns a non-nil
error. That error string is written to be user-facing — show it.

```ts
const handleLaunch = async (region: string, index: number) => {
  setLaunching(`${region}-${index}`);
  try {
    await LaunchInstallation(region, index);
    toast({ title: 'Launched', description: installation.name });
  } catch (error) {
    toast({
      variant: 'destructive',
      title: 'Launch failed',
      description: String(error),
    });
  } finally {
    setLaunching(null);
  }
};
```

Three things are load-bearing here: the `try`/`catch`, the toast on the failure
path, and the `finally` that clears the pending indicator. A `catch` that only
calls `console.error` is an invisible failure — the user has no console.

## Re-read after mutating

The Go side validates, sanitizes, and may reject or adjust what you sent (an
empty region is deleted, a name is trimmed). Do not assume your local state
matches what was persisted:

```ts
await RenameRegion(oldName, newName);
setConfig(await GetConfig());     // authoritative
```

Optimistic updates are acceptable only for drag-and-drop, where the interaction
needs to feel immediate — and even then, reconcile with a `GetConfig()` once the
reorder call resolves, and roll back on rejection.

## Wails runtime events

Window lifecycle events come from `@wailsio/runtime`. `Events.On` returns an
unregister function; return it from `useEffect` or the listener leaks and fires
twice after a hot reload.

```ts
useEffect(() => {
  const unregister = Events.On('common:WindowClosing', async () => {
    try {
      await HandleWindowClose();
    } catch (error) {
      console.error('Error handling window close:', error);
    }
  });
  return unregister;
}, []);
```

Events currently in use:

| Event | Purpose |
|-------|---------|
| `common:WindowClosing` | Calls `HandleWindowClose()` so the backend can minimize to tray instead of exiting |
| `common:WindowDidShow` | Calls `UpdateWindowVisibility(true)` |
| `common:WindowDidHide` | Calls `UpdateWindowVisibility(false)` |

When multiple listeners are registered in one effect, return a cleanup function
that calls every unregister:

```ts
return () => {
  unregisterShow();
  unregisterHide();
};
```

## What not to reach for

No `fetch`, no `axios`, no react-query, no SWR, no service layer, no API client
module. There is no server. If you find yourself wanting a cache invalidation
strategy, what you actually want is to call `GetConfig()` again.
