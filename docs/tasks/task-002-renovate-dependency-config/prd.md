# Renovate Dependency Management — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-09-10
---

## 1. Overview

The project has no automated dependency management. Every version in the repo is
pinned by hand across four places that can drift apart independently: `go.mod`,
`frontend/package.json`, the `uses:` lines in two GitHub Actions workflows, and a
`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24` literal that
appears **three separate times** across those workflows.

That last one is the real hazard. The `wails3` CLI generates the TypeScript
bindings and the `.syso` resource, while `go.mod` pins the `wails/v3` library the
binary compiles against. Nothing enforces that the two agree. A `go mod tidy` or a
manual `go.mod` bump that moves the library without editing all three CLI literals
produces bindings from one alpha and a binary from another — and Wails v3 is
pre-1.0 with an API that changes between alpha releases, which is the documented
source of most of this repo's historical churn.

The counterweight: green CI here means "compiles and unit tests pass." It does not
mean the tray icon renders, the window opens, or the app launches. So an
update-automation policy that trusts CI to gate a Wails bump would be automating
exactly the failure mode this project has already paid for six commits to learn.
The policy below is therefore deliberately asymmetric: aggressive on things CI can
actually vouch for, manual on things it cannot.

## 2. Goals

Primary goals:

- Renovate opens PRs for `go.mod`, `frontend/package.json`, and GitHub Actions.
- Low-risk updates that CI genuinely verifies land without human effort.
- `github.com/wailsapp/wails/v3` and every major bump require a human decision.
- The `wails3` CLI version stops being a copy-pasted literal, so it cannot drift
  from the library version in `go.mod`.

Non-goals:

- Renovate's dashboard/bot hosting decisions beyond enabling the GitHub App on the
  repo (an account-level action for the maintainer, not a code change).
- Self-hosting Renovate in Actions. The GitHub App is sufficient at this scale.
- Automating the Go toolchain version (`go 1.24` in `go.mod`, `GO_VERSION` in the
  workflows). A Go minor bump interacts with build tags and the Windows toolchain;
  keep it manual.
- Changing branch protection or review requirements.
- Bumping any dependency as part of this task. Configuration only; the PRs
  Renovate then opens are separate work.

## 3. User Stories

- As the maintainer, I want a patch bump to a Radix or Tailwind package to merge
  itself once CI is green, so I never spend attention on it.
- As the maintainer, I want a Wails alpha bump to arrive as a PR I explicitly
  review, because only a manual Windows run can tell me whether the tray still works.
- As the maintainer, I want one place to change the Wails version, so the CLI and
  the library cannot disagree.
- As a contributor, I want Actions pinned and updated automatically so builds do
  not break on a deprecated runner action — the failure that produced commit
  `8f0e710`.

## 4. Functional Requirements

### 4.1 Config file

- FR-1. Add `.github/renovate.json` with `$schema` set to
  `https://docs.renovatebot.com/renovate-schema.json`, extending
  `config:recommended`.
- FR-2. Enable the `gomod`, `npm`, and `github-actions` managers. No others are
  relevant — there is no Docker, no Nix, no Gradle in this repo.
- FR-3. Concurrency and rate limits set so the queue stays reviewable:
  `prConcurrentLimit: 5`, `prHourlyLimit: 2`.
- FR-4. A dependency dashboard issue is enabled, so pending-but-unmerged updates
  are visible in one place.
- FR-5. Schedule updates outside the working week (e.g. `before 6am on monday`) so
  PR noise arrives in one batch rather than continuously.

### 4.2 Automerge policy

- FR-6. **Automerge:** `github-actions` digest/patch/minor updates, and `npm`
  `devDependencies` patch and minor updates. Rationale: CI's `tsc` and `npm run
  build` genuinely verify the frontend toolchain, and Actions bumps are what broke
  main before.
- FR-7. **Automerge:** `npm` non-dev patch updates, grouped into a single PR.
- FR-8. **Manual review, never automerge, and labelled:** any update to
  `github.com/wailsapp/wails/v3`. Label `wails-alpha` and add a PR body note that a
  manual Windows check of the tray, window state, and process launch is required
  before merge, since CI cannot verify any of them.
- FR-9. **Manual review, never automerge:** every `major` update in every manager.
- FR-10. **Manual review:** non-dev `npm` minor updates for `react`, `react-dom`,
  `tailwindcss`, and the `@dnd-kit/*` family. These carry the UI behaviour the spec
  requires (32x32 icon rows, within-region drag reordering) and the frontend has no
  test runner — `tsc` will not catch a behavioural regression in drag-and-drop.
- FR-11. Automerge uses the platform's own merge, requires CI success, and does not
  bypass any branch protection that exists or is added later.

### 4.3 Grouping

- FR-12. Go module updates other than Wails are grouped into one PR
  ("go dependencies").
- FR-13. `@radix-ui/*` are grouped ("radix-ui"); `@dnd-kit/*` are grouped
  ("dnd-kit"); ESLint/TypeScript/Vite tooling is grouped ("frontend tooling").
- FR-14. GitHub Actions updates are grouped into one PR ("github actions").
- FR-15. `github.com/wailsapp/wails/v3` is excluded from every group and always
  gets its own PR.

### 4.4 Wails CLI version single-sourcing

- FR-16. The `wails3` CLI version becomes a single workflow-level `env` value —
  `WAILS_VERSION` in each of `.github/workflows/main-build.yml` and
  `.github/workflows/pr-build.yml` — referenced by every `go install ...@` line.
  There are currently three literal `@v3.0.0-alpha.24` occurrences (one in
  main-build, two in pr-build: the `build` job and the `lint` job).
- FR-17. Renovate keeps `WAILS_VERSION` in step with `go.mod` via a `regexManagers`
  (custom manager) rule matching the `WAILS_VERSION:` assignment, with
  `depName: github.com/wailsapp/wails/v3` and `datasource: go`, so the CLI bump
  rides in the same PR as the library bump and inherits the FR-8 manual-review rule.
- FR-18. Add a CI assertion that the CLI and library versions agree: after
  installing the CLI, compare `WAILS_VERSION` against the `github.com/wailsapp/wails/v3`
  version resolved in `go.mod` (`go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3`)
  and fail the job on mismatch. This is the requirement that makes the drift
  impossible rather than merely unlikely, and it holds even for hand-edited bumps
  that never go through Renovate.

### 4.5 Documentation

- FR-19. `README.md` (or `CLAUDE.md`, whichever the maintainer prefers as the home
  for contributor process) gains a short "Dependency updates" note stating: what
  automerges, that a Wails bump needs a manual Windows check, and that
  `WAILS_VERSION` and `go.mod` are asserted to match in CI.

## 5. Binding Surface

**None.** No Go code changes, no `App` methods added, removed, or altered, and no
bindings regeneration.

## 6. Configuration Schema

**None.** No change to `config.json`, `settings.json`, `config.Installation`,
`config.Settings`, or any version field. Nothing this task touches is read by the
running application.

## 7. Component Impact

| Component | Change |
|---|---|
| `.github/renovate.json` | **New.** The whole policy (FR-1..FR-15, FR-17). |
| `.github/workflows/pr-build.yml` | Add `WAILS_VERSION` to `env`; replace both `@v3.0.0-alpha.24` literals; add the version-agreement assertion (FR-16, FR-18). |
| `.github/workflows/main-build.yml` | Same, for its single literal. |
| `README.md` | Dependency-update policy note (FR-19). |
| Go packages, `frontend/src` | Untouched. |

Note: `main-build.yml` was rewritten in `bee1b87` on `chore/pipeline-and-housekeeping`
(bindings-generation fix, arch passing, release-trigger change). This task branches
from `main`, so rebase onto that work before editing the workflow to avoid a
conflict in the same `env` block.

## 8. Non-Functional Requirements

- **No behavioural change to the application.** The built executable must be
  byte-for-byte equivalent in intent; only CI plumbing and a new config file change.
- **Workflows must still be valid.** Both files parse as YAML and both jobs run to
  the same result as before this task, verified by a CI run on the task PR — the
  `env`-variable substitution in a `run:` step is the kind of thing that silently
  expands to an empty string and installs `wails3@latest`.
- **The FR-18 assertion must fail loudly.** If `WAILS_VERSION` is empty or
  unresolvable, the job fails rather than proceeding with an implicit `@latest`.
- **Renovate config must validate.** `npx --yes --package renovate -- renovate-config-validator`
  passes locally before commit. A malformed `renovate.json` is silently ignored by
  the bot, which looks exactly like "Renovate isn't set up yet."
- **Automerge must not outrun review capacity.** FR-3's limits exist so that a
  first run against a long-neglected dependency tree does not open twenty PRs.
- **Secrets.** No new secrets. Renovate as a GitHub App needs no repo secret; if
  self-hosting is ever chosen instead, that is a separate task.

## 9. Open Questions

1. **Enabling the app.** Installing the Renovate GitHub App on `Chronicle20/atlas-tray`
   is a maintainer action outside this repo. The config lands regardless and takes
   effect when the app is enabled; the task is complete without it, but nothing
   happens until it is done.
2. **Onboarding PR.** Renovate normally opens an onboarding PR. Because
   `.github/renovate.json` is committed first, it will detect existing config and
   skip onboarding. Worth confirming on the first run rather than assuming.
3. **Alpha versioning.** Whether Renovate's `go` datasource treats
   `v3.0.0-alpha.24 → v3.0.0-alpha.25` as a patch, prerelease, or ignores it by
   default needs verification against real Renovate behaviour — `config:recommended`
   ignores unstable versions unless `ignoreUnstable: false` is set. **If this is not
   handled, the single most important dependency in the project gets no update PRs
   at all**, which would make the whole task decorative. Verify explicitly.
4. **`go mod tidy` in CI.** Both workflows run `go mod tidy && go mod verify` on
   every build, which can mutate `go.sum` mid-run and mask the exact drift FR-18
   guards against. Possibly should become `go mod download && go mod verify`, but
   that is a separate concern from Renovate.
5. **`softprops/action-gh-release`.** Currently `v2`; `v3` is out. Intentionally
   left for Renovate's first PR rather than bumped blind here.

## 10. Acceptance Criteria

- [ ] `.github/renovate.json` exists, extends `config:recommended`, and passes
      `renovate-config-validator` with no errors or warnings.
- [ ] `gomod`, `npm`, and `github-actions` managers are enabled; no others.
- [ ] `prConcurrentLimit: 5`, `prHourlyLimit: 2`, dependency dashboard enabled, and
      a weekly schedule are all set.
- [ ] A rule automerges github-actions digest/patch/minor and npm devDependency
      patch/minor updates; a rule automerges grouped npm non-dev patch updates.
- [ ] `github.com/wailsapp/wails/v3` matches a rule with `automerge: false`, its own
      PR (excluded from all groups), a `wails-alpha` label, and a PR-body note
      requiring a manual Windows check.
- [ ] All `major` updates are `automerge: false` in every manager.
- [ ] Non-dev minor updates to react, react-dom, tailwindcss, and `@dnd-kit/*` are
      `automerge: false`.
- [ ] Groups exist for go dependencies, radix-ui, dnd-kit, frontend tooling, and
      github actions.
- [ ] Prerelease handling is verified such that `v3.0.0-alpha.24 → alpha.25` will
      actually produce a PR (Open Question 3 resolved, not assumed).
- [ ] `WAILS_VERSION` is defined once per workflow and every `go install ...wails3@`
      line references it; `grep -c 'v3\.0\.0-alpha\.24' .github/workflows/` returns 0.
- [ ] A custom manager keeps `WAILS_VERSION` in step with `github.com/wailsapp/wails/v3`,
      so both move in one PR.
- [ ] Both workflows assert `WAILS_VERSION` equals the `go.mod`-resolved
      `github.com/wailsapp/wails/v3` version and fail on mismatch or on an empty value.
- [ ] A CI run on this task's PR is green, proving the `env` substitution resolves
      and the assertion passes against the current pin.
- [ ] The dependency-update policy is documented for contributors.
- [ ] No Go file, no file under `frontend/src`, and no config schema changed.
