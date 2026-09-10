# Manual Windows verification — executable icon extraction

## STATUS: NOT YET PERFORMED — ACCEPTANCE GATE OPEN

This checklist has **not been executed on Windows**. All work below was done
on a WSL/Linux development host, which cannot run `task build`'s produced
`.exe`, cannot render the system tray, and cannot exercise `ExtractIconExW`.
Green CI and a clean WSL test suite do **not** mean the icon renders. Task 7's
acceptance gate (PRD §10, "Manual Windows check completed and recorded")
remains **OPEN** until a human runs every numbered item below on a real
Windows machine and records PASS/FAIL with what was actually observed. Do not
treat this file as a completed sign-off — no item below has been ticked, and
none should be ticked by anyone who has not personally run it.

## How to complete this checklist

1. On a Windows machine with Go 1.24+, Node 18+, and the project's `task`
   CLI, `task build` from the repo root to produce `atlas-tray.exe`.
2. Launch the produced binary.
3. Work through items 1-8 below in order. For each, record:
   - Windows build/version used
   - The specific client executable(s) tested
   - PASS or FAIL
   - What was actually observed (not what was expected)
4. For any FAIL, record the exact symptom as an open finding — do not mark
   the task done with a FAIL outstanding.
5. Once every item has a real PASS, update the STATUS line at the top of
   this file and note who ran the check and when.

## Environment (fill in when run)

- Windows build/version: _not yet recorded_
- Go version: _not yet recorded_
- MapleStory client(s) used for testing: _not yet recorded_
- Date / tester: _not yet recorded_

## Checklist (unperformed — do not fill in results without running the app)

1. **Real icon renders.**
   Point a row at a real MapleStory client executable. The row must show
   that client's actual icon, not the `ImageOff` glyph and not a generic
   placeholder image.
   - Result: _NOT RUN_

2. **Transparency has no black box.**
   Use an *older* client that ships a 24-bpp or palettised icon (design
   §2.3) — explicitly **not `notepad.exe`**, which is 32-bpp with an alpha
   channel and exercises only the easy code path. The transparent corners of
   the extracted icon must show the row's background, not a solid black box.
   - Result: _NOT RUN_

3. **Missing executable produces no toast.**
   Rename or delete a configured entry's target executable, then restart the
   app. Confirm the row shows the `ImageOff` glyph, and confirm **no toast
   appears** — not a single one, and not one per row if multiple entries are
   affected.
   - Result: _NOT RUN_

4. **Custom PNG overrides the extracted icon.**
   Upload a custom PNG for an entry whose extracted icon is currently
   rendering correctly. The row must switch to display the custom PNG.
   - Result: _NOT RUN_

5. **Same-name re-upload refreshes without a restart.**
   For the same entry (name unchanged), upload a *different* PNG. The row
   must update immediately, with no app restart required. This is the
   behaviour `refreshToken` exists to drive.
   - Result: _NOT RUN_

6. **Cache survives a restart.**
   Close the app fully and reopen it. Previously-extracted icons must appear
   without a visible re-extraction delay.
   - Result: _NOT RUN_

7. **No GDI/User object handle leak.**
   Open Task Manager → Details, add the **GDI objects** and **User objects**
   columns for the app's process. Record both counts. Click Refresh in the
   app's UI twenty times. Record both counts again. They must return to
   roughly the starting values, not climb monotonically with each refresh.
   - Result: _NOT RUN_

8. **32-bpp alpha is not double-premultiplied.**
   Item 2 deliberately avoids the 32-bpp path; this item is the only one that
   exercises it, and it is the one place an unverifiable assumption lives.
   `icons/extractor_windows.go` (32-bpp branch) assumes a win32 icon colour
   bitmap carries **straight** (non-premultiplied) alpha and premultiplies it
   itself. If those bitmaps are in fact already premultiplied, the code
   premultiplies a second time and every semi-transparent pixel darkens — an
   error no automated test on any host can detect.
   Pick an executable whose icon has soft, anti-aliased edges or a drop shadow
   (a 32-bpp icon with an alpha channel — `notepad.exe` is acceptable *here*,
   unlike item 2). Render it in a row at 32x32, then open the same executable
   in Explorer at the same icon size and put the two side by side. The edge
   pixels must match: look specifically for edges that are darker in the app
   than in Explorer, or for a dark halo/outline ringing the glyph. Any such
   darkening is a FAIL and means the premultiply step must be removed.
   - Result: _NOT RUN_

## Open findings

None recorded — no item has been run yet.
