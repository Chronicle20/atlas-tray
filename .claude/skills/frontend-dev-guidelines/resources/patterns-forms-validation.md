# Forms & Validation

## Two validators, one contract

Validation exists on both sides and must agree:

- **Go** — `validation` package: `InstallationValidator`, `ConfigValidator`,
  `SettingsValidator`, `InputSanitizer`. Authoritative; it is what protects the
  config file and the process launcher.
- **TypeScript** — `src/lib/validation.ts`: `ValidationUtils` and the
  `useValidation` hook. Advisory; it exists so the user gets immediate feedback
  instead of a round trip.

**When you change a rule, change both.** A frontend rule that is stricter than
Go's silently blocks legitimate input; one that is looser produces a confusing
rejection after the user hits save. If they disagree, Go wins.

## Error shape

Both sides accumulate rather than failing fast, so every bad field is reported
at once:

```ts
export interface ValidationError {
  field: string;
  value: string;
  message: string;
  code: string;
}

export interface ValidationResult {
  valid: boolean;
  errors: ValidationError[];
}
```

Render errors against their field via `field`, not by position. Use `code` for
any programmatic branching; `message` is display text.

## What gets validated

| Field | Rules |
|-------|-------|
| Name | non-empty, length-bounded, no path separators or control characters |
| Executable path | non-empty, absolute, points at an existing file, `.exe` |
| Icon path | optional; if set, an existing `.png` |
| Arguments | optional; balanced quotes, parseable structure |
| Region | non-empty, length-bounded, trimmed |

Argument strings are parsed on the Go side by `parseArguments`, which handles
quoting and escapes. The frontend's job is to reject unbalanced quotes before
submission — not to attempt its own parse.

## Form conventions

- Validate on blur and on submit; do not validate on every keystroke of an
  untouched field.
- Disable the submit button while a bound call is in flight and show the
  pending state.
- Sanitize display, but send the user's input as typed — the Go
  `InputSanitizer` owns normalization so that hand-edited config files get the
  same treatment.
- File selection for executables and icons goes through the backend's file
  picker, not a browser `<input type="file">`. There is no upload; the app
  needs a real filesystem path, which a browser file input will not give you.

## Surfacing backend rejection

Client-side validity does not guarantee the backend accepts it — the file may
have been deleted between selection and save. Always handle the rejection:

```tsx
try {
  await AddInstallation(region, installation);
  setConfig(await GetConfig());
  onOpenChange(false);
} catch (error) {
  toast({ variant: 'destructive', title: 'Could not save', description: String(error) });
}
```

Do not close the dialog before the call resolves — the user loses their input
if it fails.
