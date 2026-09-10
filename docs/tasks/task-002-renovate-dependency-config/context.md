# Task 002 — Implementation Context

Companion to `plan.md`. Everything an implementer needs that is not a numbered step.

---

## What this task actually is

A CI-plumbing and configuration change. **No Go code, no `frontend/src`, no config
schema, no bindings regeneration, and no dependency bump.** That makes it unusual
for this repo: there is no unit test that can prove any of it correct, and the
`-tags=dev` / per-package `-race` discipline that governs every other task here
does not apply.

The two real verification surfaces are:

1. `renovate-config-validator` — proves the JSON is well-formed and every key is a
   real Renovate option.
2. A green CI run on this task's own PR, **with the assertion step's log actually
   read** — proves `${{ env.WAILS_VERSION }}` expands inside a `run:` step on both
   `windows-latest` and `ubuntu-latest`.

Everything else is verified by running the assertion locally against wrong inputs
and confirming it rejects them.

---

## Key files

| Path | Role |
|---|---|
| `.github/renovate.json` | **New.** The whole update policy. Rule order is load-bearing. |
| `.github/scripts/verify-wails-version.sh` | **New.** The CLI/library agreement assertion, written once, called from three jobs. |
| `.github/workflows/pr-build.yml` | `build` (windows-latest) + `lint` (ubuntu-latest). Currently has **no** workflow-level `env:` block; gets one carrying `WAILS_VERSION` only. Two `@v3.0.0-alpha.24` literals to replace. |
| `.github/workflows/main-build.yml` | `build` job only after the `origin/main` rewrite. Already has an `env:` block (`APP_NAME`, `GO_VERSION`, `NODE_VERSION`). One literal to replace. |
| `README.md` | Gets a `## Dependency Updates` section before `## License`. |
| `go.mod` | `require github.com/wailsapp/wails/v3 v3.0.0-alpha.24` — a **direct** requirement, so `go list -m -f '{{.Version}}'` resolves it from `go.mod` without a network fetch. **Read only; never edited by this task.** |
| `frontend/package.json` | Read to derive the grouping rules. **Never edited.** |
| `CLAUDE.md` | Untouched — the maintainer chose `README.md` as the doc home. |

---

## Maintainer decisions (design §13, now closed)

| Question | Decision |
|---|---|
| Approach A vs B for the CLI version | **Approach A** — `WAILS_VERSION` env + Renovate custom manager + CI assertion. Approach B (derive from `go.mod` inline) was rejected because it makes a Wails bump invisible in the workflow diff, and the diff is the review surface CI cannot replace. |
| Schedule timezone | **`America/New_York`** |
| Home for the policy note (FR-19) | **`README.md`**; `CLAUDE.md` unchanged. |

---

## Decisions carried from the design, with their reasons

Do not silently reverse any of these. If one looks wrong, say so in the report.

- **`enabledManagers` includes `"custom.regex"`.** The PRD's FR-2 says "enable
  gomod, npm, github-actions and no others." Taken literally that disables the
  custom manager and makes FR-17 a silent no-op. This is a correction to the PRD,
  not a scope addition.
- **The Wails `packageRules` entry is last.** Renovate applies rules in array
  order, later matches winning. Its `groupName: "wails v3"` is what pulls Wails
  back out of the `"go dependencies"` group *and* pulls the `gomod` dependency and
  the `custom.regex` `WAILS_VERSION` dependency into one PR — they share a
  `depName`, which is FR-17's actual mechanism.
- **`ignoreUnstable: false` + `respectLatest: false`, scoped to Wails only.**
  `ignoreUnstable` defaults to `true`, but its filter is not a blanket ban:
  Renovate does follow prereleases sharing the same `major.minor.patch`. All Wails
  alphas are `v3.0.0-alpha.N`, so alpha.24 → alpha.25 *would* work under stock
  `config:recommended`. That is a trap, not a reprieve — the moment the base moves
  (`v3.1.0-alpha.1`), updates are filtered out with no PR, no warning, and no
  dashboard entry, indistinguishable from "no new release yet." The rest of the
  tree keeps the stable-only default.
- **A Wails alpha-to-alpha bump is classified `patch` by Renovate.** This is why
  the Wails rule matches by **package name**, never by `matchUpdateTypes` — a
  `matchUpdateTypes`-based rule would let an alpha fall through into a
  patch-automerge rule.
- **`platformAutomerge: false`, `automergeType: "pr"`.** `main` has no branch
  protection and no required status checks (out of scope by the PRD). Under
  Renovate's default `platformAutomerge: true`, GitHub's native auto-merge treats
  a PR with no required checks as immediately mergeable and can merge **before CI
  starts** — the opposite of FR-11's intent. With `false`, Renovate merges on its
  own next run and refuses on a red branch. Cost is latency, irrelevant for a
  weekly batch. If required checks are ever added to `main`, flipping this back to
  `true` is a one-line change.
- **The assertion runs before `go install` AND before `go mod tidy`.** Both
  workflows run `go mod tidy && go mod verify` on every build; `tidy` can rewrite
  `go.sum` and re-resolve the module graph mid-run, which is exactly the mutation
  that would mask the drift. Reading `go.mod` before anything can rewrite it is
  the honest measurement. Failing before `go install` also avoids a pointless
  install on a mismatch.
- **`shell: bash` explicitly on all three assertion steps.** Required on
  `windows-latest` (default is `pwsh`); Git Bash is present there. Redundant but
  kept on `ubuntu-latest` so all three call sites are byte-identical.
- **`minimumReleaseAge` deliberately unset.** Combined with a weekly schedule it
  would delay updates by up to two weeks for no clear benefit at this scale. Its
  absence is a decision, not an oversight.

---

## Two corrections this plan makes to the design's proposed config

Both are in `plan.md` Task 5. Flag them in the implementation report so the
reviewer knows they were intentional.

1. **`tailwindcss` is a `devDependency` here, not a `dependency`.** The design's
   FR-10 rule scopes itself `"matchDepTypes": ["dependencies"]`, so it would never
   match `tailwindcss` — and the devDependency automerge rule above it would then
   automerge a Tailwind minor, precisely what FR-10 exists to prevent. The plan
   drops `matchDepTypes` from that rule and adds `@tailwindcss/vite`.
2. **The "frontend tooling" group lists ESLint packages this repo does not have.**
   `frontend/package.json` has no ESLint; the lint job runs `gofmt`, `go vet`, and
   `npx tsc --noEmit`. Non-matching `matchPackageNames` entries are harmless
   no-ops, so they stay — the group then already works if ESLint is added later.
   **Do not add ESLint** to satisfy the group; that would be a dependency change.

---

## One deliberate refinement of design §4

The design shows the assertion as an inline `run: |` block at each of the three
call sites. The plan extracts it to `.github/scripts/verify-wails-version.sh`.
Same script, same `shell: bash`, same placement — but written once rather than
three times, and directly runnable in the local discrimination test without
transcribing YAML into a shell. The design's own stated intent was "one
implementation … a single script covers all three call sites"; a real file serves
that more fully than three copies. Everything else follows the design as written.

---

## Repo facts worth knowing before you start

- **The rebase in Task 1 is not optional and is not a formality.** This worktree
  branched from `622108e`; `origin/main` is `615d909`, which rewrote
  `main-build.yml`: added a `Generate Wails bindings` step, moved
  `PRODUCTION`/`VERSION`/`ARCH` from step `env:` to Task CLI variables (`ARCH`
  matters — `build/windows/Taskfile.yml` feeds it to both `GOARCH` and `wails3
  generate syso -arch`, defaulting to the runner's own arch, so the arm64 matrix
  leg would otherwise ship an amd64 binary under an arm64 name), and deleted the
  `create-release` and `publish-tagged-release` jobs. `git diff HEAD origin/main
  -- .github/` on the pre-rebase tree is `42 insertions, 105 deletions`. Editing
  the stale copy conflicts in the exact `env:` block this task rewrites.
- **`pr-build.yml` is unchanged on `origin/main`** — no rebase surprises there.
- **The three literals**, post-rebase: `main-build.yml` `build` job,
  `pr-build.yml` `build` job, `pr-build.yml` `lint` job.
- **A workflow-level `env:` is visible to `run:` steps in every job**, so one
  declaration per file covers both `pr-build.yml` jobs.
- **`{{.Version}}` in the script is Go template syntax**, consumed by `go list`.
  It is not a GitHub Actions expression (those are `${{ }}`) and must not be
  escaped. It is close enough to be worth the comment that is in the script.
- **`::error::` prefixes** surface a failure in the Actions annotations pane, not
  only in the raw log.
- **`${WAILS_VERSION:-}` with `set -u`** is deliberate belt-and-braces: without
  the `:-`, `set -u` aborts with a less legible message before the purpose-built
  empty-value error can print. Step 3 of Task 2 tests the unset case specifically.

---

## Dependencies between tasks

```
Task 1 (rebase)  ──▶ Task 3 (main-build.yml)
                 └─▶ Task 4 (pr-build.yml)
Task 2 (script)  ──▶ Task 3, Task 4
Task 3, Task 4   ──▶ Task 6 (regex matches the real declarations)
Task 5 (config)  ──▶ Task 6
Tasks 1–7        ──▶ Task 8 (sweep, PR, CI log read)
```

Task 1 is a hard gate: nothing else may start before the rebase lands. Task 2 must
be proven discriminating **before** any workflow references the script — CI only
ever exercises the passing case, so a check that passes on everything would look
green forever.

---

## What "done" does not include

- **No manual Windows check is required for this task.** Nothing the application
  runs changes. This is worth stating precisely because every other task in this
  repo does need one.
- **Two acceptance criteria cannot be closed at merge time.** Both depend on the
  maintainer enabling the Renovate GitHub App on `Chronicle20/atlas-tray`, an
  account-level action outside this repo:
  1. The dependency dashboard shows `github.com/wailsapp/wails/v3` with a pending
     alpha update or explicitly up to date against the newest published alpha —
     the proof that `ignoreUnstable: false` works. If it shows neither, the rule
     is not taking effect and the single most important dependency in the project
     is getting no PRs, which would make the whole task decorative.
  2. No onboarding PR was opened (committing `.github/renovate.json` first should
     make Renovate detect existing config and skip onboarding).

  Record both as unchecked items in the PR description. The task is complete
  without them; nothing happens until the app is enabled.

---

## Failure modes to watch for

| Symptom | Likely cause |
|---|---|
| CI installs `wails3@` with nothing after the `@` | `${{ env.WAILS_VERSION }}` expanded empty — the `env` block is misplaced or the key is misspelled. The assertion should fail first; if it did not, the assertion step is misplaced or skipped. |
| Renovate opens no `WAILS_VERSION` PR ever | `enabledManagers` is missing `"custom.regex"`, or `matchStrings` does not match the declaration's quoting/indent. Task 6 exists to catch the second. |
| A Wails alpha gets automerged | The Wails rule is no longer last in `packageRules`, or it was rewritten to match on `matchUpdateTypes` (alpha→alpha is classified `patch`). |
| A Tailwind minor gets automerged | `matchDepTypes` was re-added to the UI-critical rule. `tailwindcss` is a devDependency here. |
| Config validates but Renovate ignores it | A renamed schema key. Use `managerFilePatterns` (not `fileMatch`), `matchPackageNames` globs (not `matchPackagePatterns`), `customManagers` + `customType: "regex"` (not `regexManagers`). Verify against `https://docs.renovatebot.com/renovate-schema.json`, not memory. |
| `npx renovate-config-validator` cannot reach the network | A blocker for that step, not a reason to skip it. Report the acceptance criterion as unverified rather than committing an unvalidated config silently. |

---

## Commit and PR conventions

- Every commit message ends with:
  `Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>`
- The PR description ends with:
  `🤖 Generated with [Claude Code](https://claude.com/claude-code)`
- Per `CLAUDE.md`, run the code-review step **before** opening the PR. Do not skip
  it because the change looks small.
