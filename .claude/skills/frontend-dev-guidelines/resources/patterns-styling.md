# Styling

## Tailwind v4 + shadcn/ui

Styling is Tailwind utility classes. This project is on **Tailwind v4**, whose
configuration and CSS entry point differ from v3 — check `src/index.css` and
`tailwind.config.js` before assuming v3 idioms apply.

Class composition goes through `cn()` from `@/lib/utils`, which merges
`clsx` conditionals with `tailwind-merge` conflict resolution:

```tsx
import { cn } from '@/lib/utils';

<div className={cn(
  'flex items-center gap-3 rounded-md px-3 py-2',
  isDragging && 'opacity-50',
  className,
)} />
```

Always accept and forward an optional `className` prop on reusable components,
and put it last in the `cn()` call so callers can override.

## UI primitives

`src/components/ui/` holds shadcn-generated primitives: `button`, `dialog`,
`input`, `label`, `toast`, `toaster`. They wrap Radix and use
`class-variance-authority` for variants.

- **Use them.** Do not hand-roll a button or a modal.
- **Extend by variant**, not by wrapping. A new button appearance is a new
  `cva` variant in `button.tsx`, not a `<Button className="…">` repeated across
  the codebase.
- **Add new primitives following the same pattern** — Radix underneath, `cva`
  for variants, `cn()` for composition, forwarded refs.

## Inline styles

Avoid style objects. The one legitimate use is a dnd-kit transform, which must
be computed per render:

```tsx
const style = { transform: CSS.Transform.toString(transform), transition };
```

Anything else — spacing, color, sizing, layout — is a utility class.

## Desktop context

This renders in a fixed-size webview, not a browser at arbitrary widths.

- The window has a saved size and position; design for the default 800×600 and
  degrade gracefully when the user resizes.
- Responsive breakpoints are mostly noise here. Don't add `sm:`/`md:`/`lg:`
  variants speculatively.
- The installation list is the scroll container — the window itself should not
  scroll.
- Icons render at 32×32 per the requirements.
- No hover-only affordances for anything essential; keep actions discoverable.

## Toasts

Feedback goes through `useToast` from `@/hooks/use-toast`, with `<Toaster />`
mounted once in `App`. Use `variant: 'destructive'` for failures. Toasts are the
only channel the user has for backend errors — the app has no console and no
status bar.
