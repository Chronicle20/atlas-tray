---
name: frontend-dev-guidelines
description: Skill for writing and modifying the atlas-tray React frontend — Wails-generated bindings as the data layer, shadcn/ui + Tailwind v4 components, dnd-kit reordering, and toast-based error surfacing.
---

# atlas-tray Frontend Guidelines

## Purpose

Activate when working on any TypeScript or React code under `frontend/`. This
is a Wails-hosted desktop UI, not a web app: there is no router, no server, no
API client, and no data-fetching library. The "backend" is a set of generated
functions that call directly into Go.

## When to Use

Activate when working on:

- Any file under `frontend/src/`
- Components, dialogs, hooks, or validation in the UI
- Anything importing from `../bindings/github.com/Chronicle20/atlas-tray/…`
- Anything importing from `@wailsio/runtime`

---

## Quick Start Checklist

- [ ] **FE-1** Data comes from generated bindings; no `fetch`, no API client, no react-query
- [ ] **FE-2** Types come from generated binding models, not hand-written duplicates
- [ ] **FE-3** Every bound call is wrapped in try/catch and failures surface as a toast
- [ ] **FE-4** Local state is refreshed from the backend after a mutation, not optimistically assumed
- [ ] **FE-5** Components are function components with an explicit `Props` interface
- [ ] **FE-6** UI primitives come from `@/components/ui/`; new primitives follow the shadcn pattern
- [ ] **FE-7** Styling is Tailwind utilities composed via `cn()`; no inline style objects except for dnd transforms
- [ ] **FE-8** Wails event listeners return their unregister function from `useEffect`
- [ ] **FE-9** Destructive actions go through a confirmation dialog
- [ ] **FE-10** `npm run build` passes (this runs `tsc`; a type error is a failure)

---

## Standard Implementation Workflow

1. **Implement** the component or hook.
2. **If a bound method changed**, regenerate bindings on the Go side
   (`wails3 generate bindings`) before writing frontend code against it.
   Importing a function that does not exist yet fails at runtime, not compile
   time, if the binding file is stale.
3. **Verify**:
   ```bash
   wails3 generate bindings          # from repo root; required on a fresh clone
   cd frontend && npm ci && npm run build
   ```
   There is no test runner in this project. `tsc` is the entire safety net —
   treat any type error as a failing test. `TS2307` on binding imports means
   bindings were never generated, not that the source is wrong.
4. **Report actual output.** Do not claim frontend tests pass; there are none.

---

## Key Principles

1. **The bindings are the data layer.** Generated async functions are the only
   way to reach state. Treat them like remote calls: they can fail, and they
   must be awaited.
2. **The backend owns the truth.** After any mutation, re-read from the backend
   rather than mutating local state and hoping it matches what was persisted.
3. **Every failure is visible.** This app has no console for the user. A caught
   error that is only `console.error`'d is an invisible failure — it needs a
   toast.
4. **It is a desktop window, not a page.** No routing, no URLs, no deep links.
   Navigation is dialogs and collapsible sections.
5. **Order is meaningful.** Installations within a region are user-ordered via
   drag and drop and persist immediately. Regions are always alphabetical.

---

## Structure

| Path | Contents |
|------|----------|
| `src/App.tsx` | Root component: config state, dialog state, event wiring |
| `src/components/` | Feature components (`RegionSection`, `InstallationItem`, dialogs) |
| `src/components/ui/` | shadcn primitives (`button`, `dialog`, `input`, `label`, `toast`) |
| `src/hooks/use-toast.ts` | Toast state hook |
| `src/lib/validation.ts` | `ValidationUtils` + `useValidation`, mirroring the Go validators |
| `src/lib/utils.ts` | `cn()` class merger |
| `bindings/github.com/Chronicle20/atlas-tray/` | **Generated. Never edit by hand.** |

## Stack

React 18, TypeScript 5, Vite 5, Tailwind v4, Radix primitives via shadcn/ui,
`lucide-react` icons, `@dnd-kit` for reordering, `@wailsio/runtime` for events.

---

## Navigation Guide

| Topic | Reference |
|-------|-----------|
| Calling Go & Wails Events | [resources/patterns-bindings.md](resources/patterns-bindings.md) |
| Components & Dialogs | [resources/patterns-components.md](resources/patterns-components.md) |
| Forms & Validation | [resources/patterns-forms-validation.md](resources/patterns-forms-validation.md) |
| Styling | [resources/patterns-styling.md](resources/patterns-styling.md) |
| Anti-Patterns | [resources/anti-patterns.md](resources/anti-patterns.md) |
