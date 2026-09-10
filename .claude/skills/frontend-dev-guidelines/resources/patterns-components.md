# Components & Dialogs

## Component shape

Named function components with an explicit props interface, exported by name:

```tsx
interface InstallationItemProps {
  installation: Installation;
  region: string;
  index: number;
  sortableId?: string;
  isDraggable?: boolean;
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  isLaunching?: boolean;
}

export function InstallationItem({
  installation,
  region,
  index,
  isDraggable = false,
  onLaunch,
  ...
}: InstallationItemProps) { }
```

Conventions:

- Optional callbacks (`onEdit?`, `onDelete?`) mean the affordance is hidden
  when not supplied — that is how a read-only variant is expressed.
- Boolean props default in the destructuring (`isDraggable = false`), not in
  the body.
- Pending state is passed down as a prop (`isLaunching`), not fetched or
  derived inside the leaf.
- Default export is only used for `App`. Everything else is a named export.

## Where state lives

`App.tsx` owns the application state: the `Config`, loading and launching
flags, and every dialog's open/closed state plus its payload:

```tsx
const [editDialogOpen, setEditDialogOpen] = useState(false);
const [editDialogData, setEditDialogData] = useState<{
  region: string;
  installationIndex: number;
  installation: Installation;
} | null>(null);
```

Feature components are presentational and call up through callbacks. Do not
fetch config inside `RegionSection` or `InstallationItem` — they receive what
they render.

Pair each dialog's `open` boolean with a nullable data object rather than
scattering the fields as separate state. Clear the data when the dialog closes
so a stale payload cannot flash on the next open.

## Dialogs

Dialogs are Radix-based shadcn `Dialog` primitives from `@/components/ui/dialog`.
There is one component per operation — `AddEntryDialog`, `EditEntryDialog`,
`DeleteEntryDialog`, `RenameRegionDialog` — rather than one dialog with a mode
prop. Keep it that way: their fields, validation, and confirmation semantics
differ enough that a combined component becomes a tangle of conditionals.

Each dialog:

- Receives `open` and an `onOpenChange` handler
- Receives the entity it operates on (or nothing, for add)
- Calls back with the result; it does not call bindings itself when the parent
  already owns the refresh
- Resets its internal form state when it closes

**Destructive actions require confirmation.** Deleting an installation goes
through `DeleteEntryDialog`, never a direct call from a button. The confirmation
names the specific thing being deleted.

## Drag and drop

Reordering uses `@dnd-kit`. `InstallationItem` consumes `useSortable` and
applies the transform:

```tsx
const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: sortableId });
const style = { transform: CSS.Transform.toString(transform), transition };
```

Rules:

- Reordering is **within a region only** — never across regions.
- Drag handles are explicit (`GripVertical`), so a drag never competes with the
  launch click.
- The new order persists immediately via `ReorderInstallationsInRegion`, then
  reconciles with a `GetConfig()`.
- `sortableId` must be stable and unique across the whole list.

## Icons and empty states

`lucide-react` supplies icons (`Play`, `Edit3`, `Trash2`, `Plus`, `RefreshCw`,
`GripVertical`). Installation icons come from the backend, which extracts them
from the executable or uses a configured PNG; always render a fallback when the
icon is missing rather than a broken image.

A region with no installations should not exist — the backend deletes it. If
you are rendering an empty-region state, something upstream is wrong.
