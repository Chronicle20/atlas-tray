# task-005 — Manual Windows Verification

CI green means "compiles and unit tests pass on windows-latest". None of the
automated tests in this task prove the window actually vanishes, that no taskbar
button appears, or that the interceptor does not destabilise the message loop.
Run this on a real Windows 10 1809+ / Windows 11 desktop before calling the task
done.

Build: `task build`, then launch the produced binary (not `wails3 dev`, so the
production build tags and the `-H windowsgui` link are the ones under test).

## Default behaviour (`minimizeToTray` absent or `true`)

- [ ] Pressing minimize hides the app with **no** visible taskbar flash and no
      minimize animation.
- [ ] While hidden, there is no taskbar button; the tray icon is present.
- [ ] Clicking the tray icon restores the window at its prior size and position,
      focused and immediately interactive (typing and clicking work without a
      drag or a second click).
- [ ] Repeated minimize/restore cycles (10+) do not panic, leak a window, or
      leave a stuck taskbar button.
- [ ] `settings.json` shows `"visible": false` while hidden and `true` after
      restore.

## Opt-out (`"minimizeToTray": false`, edited by hand, app restarted)

- [ ] Minimize goes to the taskbar exactly as it did before this change.
- [ ] Restoring from the taskbar produces a usable window.
- [ ] Close still minimizes to tray, confirming the two settings are
      independent.

## Tray unavailable

- [ ] With the tray failing to initialise, minimize goes to the taskbar and the
      app stays reachable.

## Non-regression on other window commands

- [ ] Maximize, restore, close, move, and resize are all unaffected.
- [ ] <kbd>Win</kbd>+<kbd>D</kbd> minimizes to the taskbar (expected: out of
      scope per FR-5) and restoring from there produces a usable window that can
      then be minimized to the tray normally.
- [ ] Quitting while tray-minimized and relaunching starts hidden to tray, per
      `window.visible` = `false`.
- [ ] No panic on startup or on exit.

## Result

Record pass/fail and the Windows build tested here:
