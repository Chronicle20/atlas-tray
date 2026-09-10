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

## Open question

The first screenshot shows the window visible immediately at startup. After the
`ApplicationStarted` change that happens only when the tray failed to initialize
(fallback) or when the saved state was `visible: true`; the reported
`settings.json` had `visible: false`. Whether a tray icon is now present was not
stated. If it is not, the icon fix did not land and the tray failure is being
masked by the fallback — build with `go build -o atlas-tray-debug.exe .` (no
`production` tag, no `-H windowsgui`) and run from PowerShell to see the
warning.

## Follow-up worth filing

An uncaught render error blanks the window with no way to see why: no console,
no error boundary, no devtools in a production Wails build. A top-level error
boundary that renders the message would have turned this into a one-line report
instead of a screenshot.
