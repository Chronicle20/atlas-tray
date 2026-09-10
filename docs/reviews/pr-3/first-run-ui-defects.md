# First-run UI defects — diagnosis

Reported after the startup crash was fixed and the window appeared: the main
screen and the add-installation form were unstyled, typing into the region field
blanked the window, and the X button closed the whole application instead of
minimising to tray.

## 1. Tailwind never compiled

`frontend/src/index.css` opens with `@import "tailwindcss"`, which resolves to
`node_modules/tailwindcss/index.css`. That file ends with:

```css
@layer utilities { @tailwind utilities; }
```

`@tailwind utilities` is expanded only by a Tailwind build plugin. There was
none: `vite.config.ts` registered `react()` and nothing else, there was no
`postcss.config.*`, and neither `@tailwindcss/vite` nor `@tailwindcss/postcss`
appeared in `package.json`. Preflight and the theme variables shipped; every
utility class in the app compiled to nothing.

Two things followed. The visible layout came from `frontend/public/style.css`,
the Wails template stylesheet still linked from `index.html` — it centres the
body with flex, sizes every `button` to 60×30px and sets `h1` to 3.2em, which is
exactly the reported rendering. And because the project has no
`tailwind.config.js`, the shadcn tokens (`--background`, `--border`, …) were
never bound to utilities: in v4 `bg-background` exists only if a
`--color-background` theme variable declares it, so installing the plugin alone
would still have produced nothing.

Fixed by adding `@tailwindcss/vite`, republishing the tokens in a
`@theme inline` block, pointing the `dark:` variant at the `.dark` class the
tokens are scoped to, and deleting the template stylesheet.

## 2. Blank window on the first keystroke

`useValidation` returned bare references to `ValidationUtils`' static methods.
Called as `validation.validateRegionName(v)`, `this` binds to the returned
object literal, which has no `byteLength` or `isAbsolutePath`. The first
non-empty value threw `TypeError: this.byteLength is not a function` from inside
`AddEntryDialog`'s validation `useEffect`; an uncaught error in an effect
unmounts the React tree, leaving only the window background. `EditEntryDialog`
and `RenameRegionDialog` shared the defect.

Fixed by binding each method to `ValidationUtils`.

## 3. X closed the application

The close was intercepted from the frontend via
`Events.On("common:WindowClosing")` awaiting `HandleWindowClose`. That cannot
work. Wails registers its own listener on `Common.WindowClosing` which destroys
the window (`webview_window.go:281-286`), and `HandleWindowEvent`
(`webview_window.go:833-859`) runs every *hook* first — aborting the whole
listener set if one cancels the event — then dispatches each *listener* in its
own goroutine. The frontend handler ran alongside the destroy listener, and the
bool it awaited had nowhere to go.

Fixed by registering the interception in `main.go` as a hook via
`mainWindow.RegisterHook(events.Common.WindowClosing, ...)`, cancelling the
event when `HandleWindowClose` returns false. When the tray failed to
initialize the close is allowed through — cancelling it would leave a window the
user cannot dismiss and no icon to restore it from.

## Fixes

| Commit | Change |
|---|---|
| `8d1147a` | Compile Tailwind; drop the template stylesheet |
| `e802b16` | Bind `ValidationUtils` statics in `useValidation` |
| `be525bc` | Minimise to tray from a Go window-closing hook |

## Verification status

Tailwind: verified locally by building `src/index.css` through a throwaway
CSS-only Vite entry and grepping the emitted bundle — `.flex`, `.h-12`,
`.gap-2`, `.rounded-md`, `.bg-background{background-color:hsl(var(--background))}`
and `.border-border` are all present, where before the file emitted no utilities.

Validation: reproduced and verified by bundling `validation.ts` with esbuild and
calling it from node. The detached reference throws the `TypeError` above; the
bound one returns `[]` for a valid region, name, path and args.

Close-to-tray: not verifiable on the Linux dev host — the root package needs
pkg-config/GTK to compile. Windows CI checks that it builds; the behaviour needs
a manual run.

## Resolved: the tray is working

The concern was that the window appearing at startup meant the tray had failed
and the `ApplicationStarted` fallback was masking it. It had not: the tray icon
is present on the rebuilt exe, which also confirms the icon root cause recorded
in `startup-crash.md`. The window was reached through the tray, not through the
fallback path.

## Follow-up worth filing

An uncaught render error blanks the window with no way to see why: no console,
no error boundary, no devtools in a production Wails build. A top-level error
boundary that renders the message would have turned this into a one-line report
instead of a screenshot.

## Round two

### 4. "config path not set" on every write (fixed, `42338be`)

Wails discovers service lifecycle callbacks by type-asserting the instance
against `application.ServiceStartup` / `application.ServiceShutdown`
(`application.go:644,665`, `services.go:98,118`). `App` implemented
`OnStartup(ctx, options)` and `OnShutdown(ctx)`, which satisfy neither, so
neither ever ran. The failure was silent: the app started with a `ConfigManager`
whose `configPath` was still `""`, because only `ConfigManager.LoadSettings`
sets it and `main.go` loads settings through the `SettingsManager` directly.
Every save then hit the guard at `config.go:164`. This is also why `config.json`
was never created on the very first run. Settings were never saved on exit
either.

Renamed both, and added compile-time interface assertions in `app.go`. That
assertion is the part that was missing: `first_run_test.go` called
`app.OnStartup` directly, so it passed while production never invoked it.
Calling a lifecycle method from a test proves nothing about whether Wails is
registered to call it.

### 5. White empty window on first launch — NOT INVESTIGATED

Reported: initial launch leaves an empty white launcher window up until the user
interacts with it. (An accompanying terminal console is expected in a non-
production build.)

Nothing has been checked yet. Starting points, cheapest first:

- Whether it reproduces at all now that `ServiceStartup` runs. The frontend
  calls `GetConfig` on mount; with the ConfigManager uninitialised that path was
  failing, which could account for an empty render.
- Why the window is visible at startup in the first place. The
  `Common.ApplicationStarted` handler in `main.go` shows it only when the tray
  failed or when the saved state is `visible: true`; the tray now works, so
  check whether `settings.json` has flipped to `visible: true` and whether that
  is intended for a tray-first app.
- If it still reproduces with content missing rather than the window merely
  being unwanted: white is the window's `BackgroundColour`
  (`main.go`, `NewRGB(255,255,255)`), so a blank window means the webview has
  not painted. Wails has a known Windows repaint-on-first-show behaviour worth
  checking against the alpha.24 source before treating it as ours.
