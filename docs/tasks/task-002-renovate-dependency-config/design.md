# Renovate Dependency Management — Design

Task: `task-002-renovate-dependency-config`
PRD: `docs/tasks/task-002-renovate-dependency-config/prd.md`
Status: Proposed
Created: 2026-09-10

---

## 1. Scope and shape of the change

This task adds one new file and edits two existing ones. No Go code, no
`frontend/src`, no config schema, no bindings regeneration. That makes it
unusual for this repo: **there is no unit test that can prove any of it
correct.** The only real verification surfaces are

1. `renovate-config-validator` (proves the JSON is well-formed and every key
   is a real Renovate option), and
2. a green CI run on this task's own PR (proves the `env` substitution
   resolves and the version assertion passes against the current pin).

Everything below is organised around that fact: prefer the design that fails
loudly in CI over the design that is merely *probably* right.

---

## 2. Prerequisite — rebase onto `origin/main` before touching workflows

**This is not optional and it is the first task of implementation.**

The PRD (§7) warned that `main-build.yml` had been rewritten in `bee1b87` on
`chore/pipeline-and-housekeeping`. That branch has since merged: `origin/main`
is now `615d909` ("Merge pull request #4 from
Chronicle20/chore/pipeline-and-housekeeping"). This worktree branched from
`622108e` and is **105 lines behind** on `main-build.yml` alone
(`git diff --stat HEAD origin/main -- .github/` → `42 insertions, 105
deletions`).

Editing the copy currently in this worktree would produce a conflict in
exactly the `env:` block and the `Install Wails` step this task rewrites.

Verified state on `origin/main` (`git grep -n 'v3\.0\.0-alpha\.24' origin/main -- .github/`):

| File | Line | Job |
|---|---|---|
| `.github/workflows/main-build.yml` | 54 | `build` |
| `.github/workflows/pr-build.yml` | 42 | `build` |
| `.github/workflows/pr-build.yml` | 113 | `lint` |

Three literals, as the PRD said. `main-build.yml` on `origin/main` already
carries a workflow-level `env:` block (`APP_NAME`, `GO_VERSION`,
`NODE_VERSION`) — `WAILS_VERSION` slots in there. `pr-build.yml` has **no
workflow-level `env:` block at all** and hardcodes `go-version: '1.24'` and
`node-version: '20'` inline in both jobs. This design adds only
`WAILS_VERSION`; harmonising `GO_VERSION`/`NODE_VERSION` into an `env` block is
deliberately out of scope (see §11).

Note that a workflow-level `env:` is visible to `run:` steps in every job, so
one declaration per file covers both `pr-build.yml` jobs.

---

## 3. Decision 1 — how the CLI version stops drifting from the library

This is the core architectural choice. Three options were considered.

### Approach A — `env: WAILS_VERSION` + a CI equality assertion **(recommended, and what the PRD specifies)**

One `WAILS_VERSION` per workflow file; all three `go install` lines reference
`${{ env.WAILS_VERSION }}`; a dedicated step asserts `WAILS_VERSION` equals the
`go.mod`-resolved version and fails otherwise. A Renovate custom manager keeps
the literal in step with `go.mod` so both move in one PR.

- **Pro:** the Wails version appears as a literal in the workflow diff. For the
  one dependency in this repo that requires a human to boot Windows and look at
  the tray, a reviewer seeing `-v3.0.0-alpha.24 / +v3.0.0-alpha.25` in
  `.github/workflows/` is worth real money.
- **Pro:** the assertion catches hand-edited bumps too, not just Renovate's.
- **Con:** three moving parts (env, custom manager, assertion) where one would
  technically do.

### Approach B — derive the CLI version from `go.mod` at install time (rejected)

```yaml
- name: Install Wails
  shell: bash
  run: go install github.com/wailsapp/wails/v3/cmd/wails3@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)
```

Drift becomes structurally impossible — there is only one version in the repo,
so no assertion and no custom manager are needed. This is genuinely the
smaller design and it deserves a fair hearing.

Rejected for two reasons. First, it deletes the reviewable signal: a Wails bump
PR would touch only `go.mod`/`go.sum`, and the fact that the *toolchain that
generates the bindings* moved becomes invisible in the diff. Given that CI
cannot verify tray rendering, window state, or process launch, the PR diff is
the review surface, and making it less legible for this specific dependency is
a bad trade. Second, `$( )` requires `shell: bash` on `windows-latest` (default
is `pwsh`), so the "one line" is really "one line plus a shell override in
three places" — and a silent failure of the substitution yields `wails3@`,
which is precisely the empty-expansion hazard NFR-2 calls out.

**If the maintainer disagrees with the first reason, Approach B collapses
FR-16, FR-17 and FR-18 into a single line and should be taken instead.** It is
a legitimate simplification, not a mistake.

### Approach C — assertion only, keep the three literals (rejected)

Keeps the copy-paste, adds a check that all three agree with `go.mod`. Fails
FR-16's stated goal ("stops being a copy-pasted literal") and leaves three
places for Renovate's custom manager to edit. No advantage over A.

**Decision: Approach A.**

---

## 4. Decision 2 — the assertion's shell and placement

### Shell

The assertion must run identically on `windows-latest` (`main-build.yml` build,
`pr-build.yml` build) and `ubuntu-latest` (`pr-build.yml` lint). Writing it
twice — pwsh for Windows, bash for Linux — doubles the surface of a step whose
entire job is to be trustworthy.

**Decision: one implementation, `shell: bash` explicitly on every occurrence.**
Git Bash is present on GitHub's Windows runners, so a single script covers all
three call sites. The explicit `shell:` key is required on Windows (default is
`pwsh`) and harmless on Linux.

### Placement

The PRD says "after installing the CLI." **This design places it before**, for
two reasons: failing fast avoids a pointless `go install` on a mismatch, and
`go install ...@$WAILS_VERSION` with a wrong-but-real version succeeds
silently, so post-install ordering buys nothing.

More importantly it must run **before** `go mod tidy && go mod verify`. Both
workflows run `tidy` on every build; `tidy` can rewrite `go.sum` and re-resolve
the module graph mid-run, which is the exact mutation Open Question 4 flags as
capable of masking drift. Reading `go.mod` *before* anything can rewrite it is
the honest measurement.

**Order in each job:** `Setup Go` → **`Verify Wails version`** → `Install
Wails` → `Verify Go modules`.

The `lint` job runs `go mod download` before installing Wails; the assertion
goes after `Setup Go` there too. `go list -m -f '{{.Version}}'` on a *direct*
requirement is satisfied from `go.mod` under Go 1.17+ module-graph pruning and
does not need a download, but placing it after `Setup Go` means the toolchain
is guaranteed present either way.

### Script

```yaml
- name: Verify Wails CLI version matches go.mod
  shell: bash
  run: |
    set -euo pipefail
    if [ -z "${WAILS_VERSION:-}" ]; then
      echo "::error::WAILS_VERSION is empty or unset; refusing to install wails3@latest implicitly."
      exit 1
    fi
    mod_version="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)"
    if [ -z "$mod_version" ]; then
      echo "::error::Could not resolve github.com/wailsapp/wails/v3 from go.mod."
      exit 1
    fi
    if [ "$WAILS_VERSION" != "$mod_version" ]; then
      echo "::error::Wails CLI/library drift: WAILS_VERSION=$WAILS_VERSION but go.mod resolves $mod_version."
      echo "Update WAILS_VERSION in this workflow and go.mod together."
      exit 1
    fi
    echo "Wails CLI and library agree: $mod_version"
```

`set -u` plus the explicit empty check is belt-and-braces: `${WAILS_VERSION:-}`
prevents `set -u` from aborting with a less legible message before the
purpose-built error can print. The `::error::` prefix surfaces the failure in
the GitHub Actions annotations pane rather than only in the log.

`{{.Version}}` inside a `run:` block is Go template syntax, not GitHub
Actions expression syntax (`${{ }}`), so there is no escaping conflict — but it
is close enough to be worth a comment in the workflow.

---

## 5. Decision 3 — prerelease handling (resolves Open Question 3)

This was flagged in the PRD as the question that decides whether the whole task
is decorative. It is now verified, and the answer is more interesting than
either "yes" or "no".

**Verified facts** (Renovate documentation and community discussions):

- `ignoreUnstable` defaults to **`true`**.
- However, the default filter is not a blanket ban. Renovate updates to an
  unstable version when *"it's the same major.minor.patch — e.g. we'd update
  from `0.115.0-beta.1` to `0.115.0-beta.2` by default but not from
  `0.115.0-beta` to `0.116.0-beta`."*

**What that means here.** Wails v3 alphas are all `v3.0.0-alpha.N`. They share
`major.minor.patch` = `3.0.0`. So `v3.0.0-alpha.24 → v3.0.0-alpha.25`
**would produce a PR under stock `config:recommended`.**

**But this is a trap, not a reprieve.** The default silently stops working at
the two moments that matter most:

- `v3.0.0-alpha.N` → `v3.0.0-beta.1` — same `3.0.0`, so probably still fine.
- `v3.0.0-alpha.N` → `v3.1.0-alpha.1` — different base, **filtered out
  silently**.
- Any future rebase of the alpha line onto a new base version — **filtered out
  silently**.

The failure mode is a no-op: no PR, no warning, no dashboard entry, and it
looks exactly like "there's no new release yet." That is unacceptable for the
single most important dependency in the project.

**Decision:** set `"ignoreUnstable": false` explicitly on the Wails package
rule, and pair it with `"respectLatest": false` (the documented companion, so
Renovate considers versions ahead of whatever the datasource reports as
latest). Both scoped to the Wails rule only — the rest of the tree keeps
`config:recommended`'s stable-only default, which is what we want for React,
Tailwind, and the Actions.

**Implementation-time verification (required, not optional):** the acceptance
criterion says this must be *verified, not assumed*. Concretely: after the
config lands and the GitHub App is enabled, confirm on the dependency dashboard
that `github.com/wailsapp/wails/v3` shows a pending update to the newest
published alpha (or is explicitly listed as up to date against the newest
published alpha). If the dashboard shows neither, the rule is not working. This
is the one acceptance criterion that cannot be closed at merge time — record it
as a post-merge check.

Secondary consequence: a prerelease-to-prerelease bump within the same base is
classified by Renovate as `patch`. The Wails rule therefore **must match by
package name, not by `matchUpdateTypes`** — otherwise an alpha bump would fall
through into a patch-automerge rule. §7's rule ordering handles this.

---

## 6. Decision 4 — automerge mechanics, and an honest gap

FR-11 says automerge "requires CI success, and does not bypass any branch
protection that exists or is added later." There is a real subtlety here.

Renovate has two automerge mechanisms:

- **`platformAutomerge: true`** (Renovate's default): hand the PR to GitHub's
  native auto-merge. GitHub merges as soon as the PR is *mergeable*. If the
  repository has **no required status checks**, "mergeable" is true
  immediately — GitHub can merge before CI has even started.
- **`platformAutomerge: false`**: Renovate merges the PR itself on its next
  run, and (with `ignoreTests` at its default `false`) refuses to merge unless
  the branch status is green.

**This repository's `main` has no branch protection configured** (the PRD
declares branch protection out of scope). Under the default,
`platformAutomerge: true`, an npm devDependency patch could be merged to `main`
with red CI. That is the opposite of the intent.

**Decision:** set `"platformAutomerge": false` and `"automergeType": "pr"`
repo-wide. This makes Renovate itself the gate and makes the FR-11 guarantee
true *today*, not conditional on branch protection someone might add later. The
cost is latency — merges happen on Renovate's next scheduled run rather than
the instant CI goes green — which is irrelevant for a weekly-scheduled batch.

If the maintainer later adds required status checks on `main`,
`platformAutomerge: true` becomes safe and slightly faster; flipping it back is
a one-line change, and the comment in the config should say so.

Related: **`minimumReleaseAge` is deliberately not set.** It is a common
supply-chain hardening knob, but combined with a weekly schedule it would delay
updates by up to two weeks for no clear benefit at this scale. Out of scope;
noted here so its absence reads as a decision rather than an oversight.

---

## 7. Decision 5 — config structure and rule ordering

Renovate `packageRules` are evaluated in array order and **later matching rules
override earlier ones**. This is the single most common way a Renovate config
does the opposite of what its author intended, and this config has two
"deny" rules (major, Wails) that must beat several "allow" rules.

**Decision: strict ordering — broad permissive rules first, restrictive
overrides last, Wails last of all.** The array reads top-to-bottom as
"group and automerge these things … except majors … except Wails."

Layout:

1. Grouping rules (FR-12, FR-13, FR-14) — `groupName` only, no automerge.
2. Automerge rules (FR-6, FR-7).
3. UI-critical manual rule (FR-10) — `automerge: false`.
4. Major rule (FR-9) — `automerge: false`, all managers.
5. Wails rule (FR-8, FR-15) — `automerge: false`, own group, label, PR note,
   `ignoreUnstable: false`.

An alternative structure — one rule per dependency family, each fully
self-contained with its own `automerge` value, no reliance on override order —
was considered and rejected. It is more verbose and it duplicates
`automerge: false` across every rule, which means a future edit has to remember
every copy. Ordered overrides are idiomatic Renovate; the mitigation is the
`description` field on every rule (Renovate renders these in the dashboard) and
the verification step in §9.

**Verified API details** (checked against
`https://docs.renovatebot.com/renovate-schema.json`, not memory — this repo's
CLAUDE.md is explicit that pre-1.0 APIs get verified, and Renovate has renamed
several of these keys):

| Key | Status |
|---|---|
| `managerFilePatterns` | **Current** name for custom-manager file matching. `fileMatch` is the old name and is **not** in the current schema. |
| `matchPackageNames` | Current; supports glob patterns (`@radix-ui/**`). |
| `matchPackagePatterns` | **Removed** from the schema. Do not use. |
| `customManagers` + `customType: "regex"` | Current. (`regexManagers`, as the PRD calls it in FR-17, is the old name.) |
| `matchStrings`, `matchStringsStrategy`, `depNameTemplate`, `datasourceTemplate`, `versioningTemplate`, `currentValueTemplate` | All confirmed present. |
| `ignoreUnstable`, `respectLatest`, `addLabels`, `prBodyNotes`, `groupName`, `automerge`, `platformAutomerge`, `automergeType`, `enabledManagers` | All confirmed present. |

**`enabledManagers` gotcha:** FR-2 says enable `gomod`, `npm`, and
`github-actions` "and no others." Taken literally that **disables the custom
manager and silently kills FR-17**. `enabledManagers` must include
`"custom.regex"`. This is a genuine correction to the PRD, not a scope
addition.

---

## 8. Proposed `.github/renovate.json`

Concrete target. The plan phase may adjust wording; the structure and the
ordering are the design.

```jsonc
{
  "$schema": "https://docs.renovatebot.com/renovate-schema.json",
  "extends": ["config:recommended"],

  "timezone": "America/New_York",
  "schedule": ["before 6am on monday"],

  "dependencyDashboard": true,
  "prConcurrentLimit": 5,
  "prHourlyLimit": 2,

  // custom.regex is required, not optional: without it the WAILS_VERSION
  // manager below never runs.
  "enabledManagers": ["gomod", "npm", "github-actions", "custom.regex"],

  // Renovate merges the PR itself and refuses on a red branch. `main` has no
  // required status checks, so platform auto-merge could merge before CI runs.
  // Flip to true only after required checks exist on main.
  "platformAutomerge": false,
  "automergeType": "pr",

  "customManagers": [
    {
      "customType": "regex",
      "description": "Keep WAILS_VERSION in the workflows in step with go.mod",
      "managerFilePatterns": ["/^\\.github/workflows/[^/]+\\.ya?ml$/"],
      "matchStrings": ["WAILS_VERSION:\\s*['\"]?(?<currentValue>v[0-9][^'\"\\s]*)['\"]?"],
      "depNameTemplate": "github.com/wailsapp/wails/v3",
      "datasourceTemplate": "go",
      "versioningTemplate": "semver"
    }
  ],

  "packageRules": [
    // --- 1. Grouping -------------------------------------------------------
    {
      "description": "Group Go module updates (Wails is excluded by the last rule)",
      "matchManagers": ["gomod"],
      "groupName": "go dependencies"
    },
    {
      "description": "Group GitHub Actions updates",
      "matchManagers": ["github-actions"],
      "groupName": "github actions"
    },
    { "description": "Group Radix UI", "matchPackageNames": ["@radix-ui/**"], "groupName": "radix-ui" },
    { "description": "Group dnd-kit",  "matchPackageNames": ["@dnd-kit/**"],  "groupName": "dnd-kit"  },
    {
      "description": "Group frontend tooling",
      "matchPackageNames": [
        "typescript", "vite", "@vitejs/plugin-react",
        "@types/**", "eslint", "eslint-**", "@typescript-eslint/**",
        "postcss", "autoprefixer"
      ],
      "groupName": "frontend tooling"
    },

    // --- 2. Automerge ------------------------------------------------------
    {
      "description": "Actions bumps are what broke main before; CI verifies them",
      "matchManagers": ["github-actions"],
      "matchUpdateTypes": ["digest", "patch", "minor"],
      "automerge": true
    },
    {
      "description": "tsc + npm run build genuinely verify the frontend toolchain",
      "matchManagers": ["npm"],
      "matchDepTypes": ["devDependencies"],
      "matchUpdateTypes": ["patch", "minor"],
      "automerge": true
    },
    {
      "description": "Runtime npm patch updates, batched into one PR",
      "matchManagers": ["npm"],
      "matchDepTypes": ["dependencies"],
      "matchUpdateTypes": ["patch"],
      "groupName": "npm patch updates",
      "automerge": true
    },

    // --- 3. UI-critical, manual -------------------------------------------
    {
      "description": "No frontend test runner; tsc cannot catch a drag-and-drop regression",
      "matchManagers": ["npm"],
      "matchDepTypes": ["dependencies"],
      "matchUpdateTypes": ["minor"],
      "matchPackageNames": ["react", "react-dom", "tailwindcss", "@dnd-kit/**"],
      "automerge": false
    },

    // --- 4. Majors, never -------------------------------------------------
    {
      "description": "Every major update is a human decision",
      "matchUpdateTypes": ["major"],
      "automerge": false
    },

    // --- 5. Wails: last, so it overrides every rule above ------------------
    {
      "description": "Wails v3 is pre-1.0; CI cannot verify tray, window, or launch",
      "matchPackageNames": ["github.com/wailsapp/wails/v3", "github.com/wailsapp/wails/v3/**"],
      "groupName": "wails v3",
      "automerge": false,
      "ignoreUnstable": false,
      "respectLatest": false,
      "addLabels": ["wails-alpha"],
      "prBodyNotes": [
        "⚠️ **Manual Windows check required before merge.** CI proves only that this compiles and unit tests pass. Verify on Windows: the tray icon renders, the window opens and restores, and launching an installation works. See CLAUDE.md, \"Platform Reality\"."
      ]
    }
  ]
}
```

Notes on specific choices:

- **`groupName: "wails v3"` satisfies FR-15.** A `groupName` unique to Wails
  both removes it from `"go dependencies"` (later rule wins) and pulls the
  `gomod` dependency and the `custom.regex` `WAILS_VERSION` dependency into
  **one** PR, because they share a `depName`. That single PR containing both
  the `go.mod` bump and the `WAILS_VERSION` bump is FR-17's actual goal.
- **`matchPackageNames` with the `/**` suffix** catches any future submodule
  path under the Wails module.
- **`versioningTemplate: "semver"`** matches the `go` datasource's default and
  is what makes the custom manager's `v3.0.0-alpha.24` parse as a prerelease
  rather than an opaque string.
- **`timezone`** must be set or `before 6am on monday` is interpreted as UTC.
  `America/New_York` is a placeholder to confirm with the maintainer.
- **JSON, not JSONC.** The comments above are for this document. The committed
  `renovate.json` uses `description` fields instead — Renovate renders those in
  the dashboard, which is strictly better than a comment nobody reads.

---

## 9. Decision 6 — `@wailsio/runtime: "latest"` (new finding, needs a call)

`frontend/package.json` pins `"@wailsio/runtime": "latest"`, currently resolving
to `3.0.0-alpha.66` in `package-lock.json`.

Two problems:

1. **Renovate cannot manage a `latest` dist-tag range.** It will skip the
   dependency. So this package gets no update PRs and no dashboard entry — it
   simply floats whenever `npm ci` regenerates the lock.
2. **It is coupled to the Go library version.** `@wailsio/runtime` is the
   JS side of the same Wails release the Go module provides. A version skew
   here is the same class of bug as the CLI/library drift this whole task
   exists to eliminate — except invisible, because there is no assertion and no
   pin.

**Decision: document it, do not fix it in this task.** Pinning
`@wailsio/runtime` to an explicit version is a dependency *change*, which the
PRD's non-goals explicitly exclude ("Bumping any dependency as part of this
task"). Doing it here would also mean choosing which alpha of the JS runtime
pairs with `v3.0.0-alpha.24`, which needs a Windows verification run.

Instead: add it to §12 as a follow-up task, and add a sentence to the README
note saying `@wailsio/runtime` is currently unmanaged. Leaving it silently
unmanaged inside a PR titled "add dependency management" would be the worst of
the three options.

---

## 10. Verification strategy

There are no unit tests, so verification is a fixed sequence. Each item is a
command with observable output, not an inspection.

**Local, before commit:**

1. `npx --yes --package renovate -- renovate-config-validator .github/renovate.json`
   — must report no errors *and* no warnings (NFR: a malformed config is
   silently ignored by the bot, which is indistinguishable from "not set up").
2. `python3 -c "import yaml,sys; [yaml.safe_load(open(f)) for f in sys.argv[1:]]" .github/workflows/*.yml`
   — or any YAML parser; proves both workflows still parse.
3. `grep -rc 'v3\.0\.0-alpha\.24' .github/workflows/` — must be `0` for both
   files (FR-16 acceptance criterion, stated as a grep in the PRD).
4. `grep -c 'WAILS_VERSION' .github/workflows/main-build.yml` — expect 3
   (declaration, assertion step reference is via `$WAILS_VERSION` env, install
   reference); `pr-build.yml` — expect the declaration plus two install
   references plus two assertion steps. The exact counts get pinned in the
   plan; the point is that a count is asserted rather than eyeballed.
5. Simulate the assertion locally on Linux:
   `WAILS_VERSION=v3.0.0-alpha.24 bash -c '<script>'` should pass, and
   `WAILS_VERSION=v3.0.0-alpha.23` and `WAILS_VERSION=` should each exit
   non-zero with the intended message. **This is the step that proves the
   assertion is discriminating** — a check that passes on everything is not a
   check. Do not skip it on the grounds that CI will run it; CI only runs the
   passing case.

**In CI, on this task's PR:**

6. Both `pr-build.yml` jobs green. This is the only proof that
   `${{ env.WAILS_VERSION }}` actually expands inside `run:` on both runner
   OSes — the exact silent-empty-string failure NFR-2 names.
7. Read the `Verify Wails CLI version matches go.mod` step's log and confirm it
   printed `Wails CLI and library agree: v3.0.0-alpha.24`. A skipped step is
   also green.

**Post-merge, cannot be closed at merge time (§5):**

8. After the maintainer enables the Renovate GitHub App, confirm on the
   dependency dashboard that `github.com/wailsapp/wails/v3` appears with a
   pending alpha update or an explicit up-to-date status, and that no
   onboarding PR was opened (Open Question 2).

**Explicitly not verified by anything here:** that the application still builds
and runs on Windows. It does not change. No manual Windows check is required
for *this* task — which is itself worth stating, because every other task in
this repo does need one.

---

## 11. Risks

| Risk | Severity | Mitigation |
|---|---|---|
| Editing workflows without rebasing onto `origin/main` | High — guaranteed conflict | §2 makes the rebase task #1 of the plan |
| `enabledManagers` omits `custom.regex`, killing FR-17 silently | High — looks configured, does nothing | Explicit in §7 and in the config; dashboard check in §10.8 |
| Rule ordering inverted, so a Wails alpha automerges | High | Wails rule last; §10 validator run; `description` on every rule |
| `${{ env.WAILS_VERSION }}` expands empty → `wails3@` | Medium | The assertion fails first, before install (§4 placement) |
| Renovate renames a config key in a future release | Medium | Keys verified against the live schema (§7); validator run is part of the definition of done |
| First run opens a wall of PRs against a neglected tree | Low | `prConcurrentLimit: 5`, `prHourlyLimit: 2`, weekly schedule |
| `go mod tidy` mutating `go.sum` mid-run masks drift | Low | Assertion runs before `tidy` (§4); the `tidy` → `download` change itself is out of scope (§12) |

---

## 12. Out of scope — recorded, not done

Carried from the PRD's non-goals plus two findings from this design:

- Enabling the Renovate GitHub App on `Chronicle20/atlas-tray` (maintainer
  account action; the config is inert until then).
- Self-hosting Renovate in Actions.
- Automating `GO_VERSION` / `NODE_VERSION` / the `go 1.24` toolchain line.
- Harmonising `pr-build.yml`'s inline `go-version`/`node-version` into a
  workflow-level `env` block.
- Branch protection and required status checks (§6 depends on their absence).
- Bumping any dependency, including `softprops/action-gh-release@v2 → v3`.
- **New:** pinning `@wailsio/runtime` off `latest` and coupling it to the Wails
  release (§9) — should become its own task.
- **New:** changing `go mod tidy && go mod verify` to `go mod download && go mod
  verify` in both workflows (PRD Open Question 4) — a real improvement, but a
  separate concern with its own verification needs.

---

## 13. Open questions for the maintainer

1. **Timezone** for the `before 6am on monday` schedule. `America/New_York` is
   assumed; say the word if it should be something else.
2. **README vs CLAUDE.md** as the home for the dependency-update note (FR-19).
   This design assumes `README.md` (contributor-facing) with no change to
   `CLAUDE.md`.
3. **Approach B** (§3) — derive the CLI version from `go.mod` and delete the
   env var, the custom manager, and the assertion. Smaller, structurally
   drift-proof, but makes a Wails bump invisible in the workflow diff. This
   design recommends against it; the call is worth making consciously.
