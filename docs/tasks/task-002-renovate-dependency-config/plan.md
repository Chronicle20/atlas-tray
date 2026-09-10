# Renovate Dependency Management Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a Renovate configuration that automates the low-risk half of this repo's dependency tree while forcing every Wails v3 bump through human review, and make the `wails3` CLI version structurally unable to drift from the `wails/v3` library version in `go.mod`.

**Architecture:** One new config file (`.github/renovate.json`) carrying the whole update policy as ordered `packageRules`; one new shell script (`.github/scripts/verify-wails-version.sh`) that asserts `WAILS_VERSION` equals the `go.mod`-resolved Wails version; and edits to both workflows that declare `WAILS_VERSION` once per file, call the assertion before anything can rewrite `go.mod`, and reference the variable at every `go install ...wails3@` site. A Renovate custom (regex) manager ties the `WAILS_VERSION` literal to the `github.com/wailsapp/wails/v3` Go dependency so both move in one PR.

**Tech Stack:** Renovate (`config:recommended`, JSON config), GitHub Actions YAML, Bash (Git Bash on `windows-latest`), Go 1.24 (`go list -m`).

**Spec:** `docs/tasks/task-002-renovate-dependency-config/design.md` (PRD: `docs/tasks/task-002-renovate-dependency-config/prd.md`)

## Global Constraints

- **No Go code, no `frontend/src`, no config schema changes.** `grep` for changed `.go`/`.ts`/`.tsx` files at the end must return nothing. No bindings regeneration.
- **No dependency is bumped by this task.** `go.mod`, `go.sum`, `frontend/package.json`, `frontend/package-lock.json`, and every `uses:` line stay exactly as they are. Configuration only.
- **Current pin is `v3.0.0-alpha.24`** — in `go.mod` (`require github.com/wailsapp/wails/v3 v3.0.0-alpha.24`) and in all three `go install` literals. `WAILS_VERSION` must be set to exactly `v3.0.0-alpha.24`, `v` prefix included, matching `go list -m -f '{{.Version}}'` output byte for byte.
- **Maintainer decisions locked in (design §13):** Approach A (env var + custom manager + CI assertion), timezone `America/New_York`, documentation home `README.md` (`CLAUDE.md` untouched).
- **Renovate schema keys are the current ones only:** `managerFilePatterns` (not `fileMatch`), `matchPackageNames` with globs (not `matchPackagePatterns`), `customManagers` + `customType: "regex"` (not `regexManagers`).
- **`enabledManagers` MUST include `"custom.regex"`** alongside `gomod`, `npm`, `github-actions`. Omitting it silently disables the `WAILS_VERSION` manager and makes FR-17 a no-op.
- **`platformAutomerge: false` and `automergeType: "pr"` are deliberate**, because `main` has no required status checks; platform auto-merge could merge before CI starts.
- **The Wails `packageRules` entry is last in the array.** Renovate applies rules in order and later matches win. Moving it breaks FR-8 and FR-15.
- **Every `packageRules` entry carries a `description`.** Renovate renders these on the dependency dashboard; they are this config's only in-band documentation (the committed file is strict JSON, no comments).
- **All commit messages** end with the trailer `Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>`.

---

## File Structure

| File | Status | Responsibility |
|---|---|---|
| `.github/renovate.json` | **Create** | The entire update policy: managers, limits, schedule, automerge mechanics, grouping, the Wails carve-out, and the `WAILS_VERSION` custom manager. |
| `.github/scripts/verify-wails-version.sh` | **Create** | Single implementation of the CLI/library agreement assertion. Called from all three jobs so the check itself is not copy-pasted three times. |
| `.github/workflows/pr-build.yml` | **Modify** | Add workflow-level `env.WAILS_VERSION`; add the assertion step to the `build` and `lint` jobs; replace both `@v3.0.0-alpha.24` literals. |
| `.github/workflows/main-build.yml` | **Modify** | Add `WAILS_VERSION` to the existing `env` block; add the assertion step to the `build` job; replace its single literal. |
| `README.md` | **Modify** | "Dependency Updates" section: what automerges, the Wails manual-Windows-check rule, the CI agreement assertion, and the `@wailsio/runtime: latest` gap. |

### Deliberate refinement of design §4

The design shows the assertion as an inline `run: |` block on every occurrence. This plan extracts it to `.github/scripts/verify-wails-version.sh` instead. Same script, same `shell: bash`, same placement — but written once rather than three times, and directly executable in Task 2's local discrimination test without transcribing YAML into a shell. The design's stated intent ("one implementation … a single script covers all three call sites") is served more fully by a real file. Everything else follows the design as written.

---

## Task 1: Rebase onto `origin/main`

The worktree branched from `622108e`. `origin/main` is now `615d909`, which rewrote `main-build.yml` (bindings-generation step added, `PRODUCTION`/`VERSION`/`ARCH` moved to Task CLI variables, the `create-release` and `publish-tagged-release` jobs removed). Editing the stale copy guarantees a conflict in the exact `env:` block and `Install Wails` step this task rewrites. This is task #1 and nothing else may start before it lands.

**Files:**
- Modify: `.github/workflows/main-build.yml` (via rebase, not by hand)

**Interfaces:**
- Consumes: nothing.
- Produces: a `main-build.yml` whose `build` job contains a `Generate Wails bindings` step and whose `Install Wails` step is the only remaining `@v3.0.0-alpha.24` literal in that file. Task 3 edits this post-rebase version.

- [ ] **Step 1: Record the pre-rebase state**

```bash
git log --oneline -3
git rev-parse HEAD
git fetch origin main
git log --oneline -1 origin/main
```

Expected: `HEAD` is the `design(...)` commit; `origin/main` is `615d909` or later.

- [ ] **Step 2: Rebase the task branch**

```bash
git rebase origin/main
```

Expected: `Successfully rebased and updated refs/heads/task-002-renovate-dependency-config.` The only commits on this branch are the PRD and design docs, which touch `docs/` only, so there is no conflict with the workflow rewrite.

If a conflict does appear, it will be in `docs/tasks/` — resolve by keeping this branch's version (`git checkout --ours <path>` is wrong here; take the working-tree content that has the full prd/design), then `git rebase --continue`. Do not `git rebase --skip`.

- [ ] **Step 3: Verify the rebase brought in the new workflow**

```bash
git diff --stat HEAD origin/main -- .github/
grep -n 'Generate Wails bindings' .github/workflows/main-build.yml
grep -rn 'v3\.0\.0-alpha\.24' .github/workflows/
```

Expected:
- The first command prints **nothing** (no divergence in `.github/`).
- The second prints one match in the `build` job.
- The third prints exactly three lines: one in `main-build.yml`, two in `pr-build.yml`.

If `git diff --stat` still prints changes to `.github/`, the rebase did not take. Stop and report; do not proceed.

- [ ] **Step 4: Confirm the branch and worktree are still correct**

```bash
git rev-parse --show-toplevel
git branch --show-current
```

Expected: path ends with `/.worktrees/task-002-renovate-dependency-config`, branch is `task-002-renovate-dependency-config`.

No commit in this task — the rebase itself rewrote history.

---

## Task 2: The version-agreement assertion script

Write the assertion and prove it is discriminating **before** any workflow references it. A check that passes on everything is not a check, and CI will only ever exercise the passing case.

**Files:**
- Create: `.github/scripts/verify-wails-version.sh`
- Test: manual invocation (no test runner exists for shell in this repo; the commands below are the test)

**Interfaces:**
- Consumes: `WAILS_VERSION` from the environment; `go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3` from the working tree's `go.mod`.
- Produces: exit 0 with `Wails CLI and library agree: <version>` on stdout when they match; exit 1 with a `::error::`-prefixed message otherwise. Tasks 3 and 4 invoke it as `bash .github/scripts/verify-wails-version.sh` under `shell: bash`.

- [ ] **Step 1: Write the script**

Create `.github/scripts/verify-wails-version.sh` with exactly this content:

```bash
#!/usr/bin/env bash
# Asserts that the wails3 CLI version pinned as WAILS_VERSION in the calling
# workflow matches the github.com/wailsapp/wails/v3 library version resolved
# from go.mod. The CLI generates the TypeScript bindings and the .syso
# resource; the library is what the binary compiles against. Nothing else in
# the repo forces them to agree, and a mismatch produces bindings from one
# alpha against a binary from another.
#
# Must run BEFORE `go mod tidy`, which can re-resolve the module graph mid-run
# and mask the drift this guards against.
#
# Note: {{.Version}} below is Go template syntax consumed by `go list`. It is
# not a GitHub Actions expression (those are ${{ }}) and must not be escaped.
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
  echo "Update WAILS_VERSION in the workflow and github.com/wailsapp/wails/v3 in go.mod together."
  exit 1
fi

echo "Wails CLI and library agree: $mod_version"
```

- [ ] **Step 2: Make it executable and confirm it parses**

```bash
chmod +x .github/scripts/verify-wails-version.sh
bash -n .github/scripts/verify-wails-version.sh && echo "SYNTAX OK"
```

Expected: `SYNTAX OK`.

- [ ] **Step 3: Prove the check FAILS on an empty value**

```bash
WAILS_VERSION= bash .github/scripts/verify-wails-version.sh; echo "exit=$?"
```

Expected output contains `::error::WAILS_VERSION is empty or unset` and `exit=1`.

```bash
env -u WAILS_VERSION bash .github/scripts/verify-wails-version.sh; echo "exit=$?"
```

Expected: same message, `exit=1`. (This is the case `set -u` would otherwise abort on with a less legible message; `${WAILS_VERSION:-}` is what keeps the purpose-built error reachable.)

- [ ] **Step 4: Prove the check FAILS on a wrong-but-plausible value**

```bash
WAILS_VERSION=v3.0.0-alpha.23 bash .github/scripts/verify-wails-version.sh; echo "exit=$?"
```

Expected output contains `Wails CLI/library drift: WAILS_VERSION=v3.0.0-alpha.23 but go.mod resolves v3.0.0-alpha.24` and `exit=1`.

- [ ] **Step 5: Prove the check PASSES on the real value**

```bash
WAILS_VERSION=v3.0.0-alpha.24 bash .github/scripts/verify-wails-version.sh; echo "exit=$?"
```

Expected: `Wails CLI and library agree: v3.0.0-alpha.24` and `exit=0`.

If `go list -m` errors out on this Linux/WSL host, do **not** work around it by weakening the script. `github.com/wailsapp/wails/v3` is a direct requirement, so `go list -m -f '{{.Version}}'` reads it straight out of `go.mod` under module-graph pruning and needs no network. Diagnose the toolchain instead, and record the actual error in the report.

- [ ] **Step 6: Commit**

```bash
git add .github/scripts/verify-wails-version.sh
git commit -m "$(cat <<'EOF'
ci: add a wails CLI/library version agreement assertion

The wails3 CLI generates the bindings and .syso; go.mod pins the library the
binary compiles against. Nothing forced them to agree. This script fails the
job on a mismatch, on an unresolvable module, or on an empty WAILS_VERSION —
so an empty expansion cannot silently become wails3@latest.

Verified discriminating locally: passes on v3.0.0-alpha.24, exits 1 on
v3.0.0-alpha.23, on WAILS_VERSION= and on an unset WAILS_VERSION.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Task 3: Wire `WAILS_VERSION` into `main-build.yml`

**Files:**
- Modify: `.github/workflows/main-build.yml` — the `env:` block (currently `APP_NAME`, `GO_VERSION`, `NODE_VERSION`) and the `build` job's `Install Wails` step.

**Interfaces:**
- Consumes: `.github/scripts/verify-wails-version.sh` from Task 2.
- Produces: the `WAILS_VERSION` declaration shape (`  WAILS_VERSION: 'v3.0.0-alpha.24'`, two-space indent, single quotes) that Task 6's custom-manager regex must match. Task 4 reuses the same declaration text.

- [ ] **Step 1: Add `WAILS_VERSION` to the workflow-level `env` block**

The block currently reads:

```yaml
env:
  APP_NAME: atlas-tray
  GO_VERSION: '1.24'
  NODE_VERSION: '20'
```

Make it:

```yaml
env:
  APP_NAME: atlas-tray
  GO_VERSION: '1.24'
  NODE_VERSION: '20'
  # Kept in step with github.com/wailsapp/wails/v3 in go.mod by the Renovate
  # custom manager in .github/renovate.json, and asserted equal in CI by the
  # "Verify Wails CLI version matches go.mod" step below.
  WAILS_VERSION: 'v3.0.0-alpha.24'
```

- [ ] **Step 2: Insert the assertion step and rewrite the install step**

In the `build` job, the steps currently run `Install Task` → `Install Wails` → `Verify Go modules`. Replace the `Install Wails` step:

```yaml
    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24
```

with these two steps, in this order:

```yaml
    # Runs before `go mod tidy` below: tidy can re-resolve the module graph
    # mid-run, which would mask the drift this asserts against.
    - name: Verify Wails CLI version matches go.mod
      shell: bash
      run: bash .github/scripts/verify-wails-version.sh

    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@${{ env.WAILS_VERSION }}
```

`shell: bash` is required — the runner default on `windows-latest` is `pwsh`. `Install Wails` keeps the default shell because `${{ }}` is expanded by Actions before the shell ever sees it.

- [ ] **Step 3: Verify the ordering and the counts**

```bash
grep -n 'WAILS_VERSION\|Verify Wails CLI\|Install Wails\|Verify Go modules' .github/workflows/main-build.yml
grep -c 'WAILS_VERSION' .github/workflows/main-build.yml
grep -c 'v3\.0\.0-alpha\.24' .github/workflows/main-build.yml
```

Expected:
- The assertion step appears **before** `Install Wails`, which appears **before** `Verify Go modules`.
- `grep -c 'WAILS_VERSION'` is **2**: the `env` declaration and the `${{ env.WAILS_VERSION }}` install reference. (The comment above the declaration deliberately does not repeat the variable name, so this count stays exact.)
- `grep -c 'v3\.0\.0-alpha\.24'` is **1** — the declaration only. The install literal is gone.

- [ ] **Step 4: Verify the file is still valid YAML**

```bash
python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/main-build.yml')); print('YAML OK')"
```

Expected: `YAML OK`.

- [ ] **Step 5: Verify the assertion step's shell and command survived as intended**

```bash
python3 - <<'EOF'
import yaml
wf = yaml.safe_load(open('.github/workflows/main-build.yml'))
env = wf['env']
assert env['WAILS_VERSION'] == 'v3.0.0-alpha.24', env
steps = wf['jobs']['build']['steps']
names = [s.get('name') for s in steps]
i = names.index('Verify Wails CLI version matches go.mod')
j = names.index('Install Wails')
k = names.index('Verify Go modules')
assert i < j < k, names
assert steps[i]['shell'] == 'bash', steps[i]
assert '${{ env.WAILS_VERSION }}' in steps[j]['run'], steps[j]
print('main-build.yml structure OK')
EOF
```

Expected: `main-build.yml structure OK`.

- [ ] **Step 6: Commit**

```bash
git add .github/workflows/main-build.yml
git commit -m "$(cat <<'EOF'
ci(main-build): single-source the wails3 CLI version and assert it

WAILS_VERSION joins the existing workflow env block and is referenced by the
go install line, so the CLI version is no longer a copy-pasted literal. The
agreement assertion runs before both `go install` and `go mod tidy`.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Task 4: Wire `WAILS_VERSION` into `pr-build.yml` (both jobs)

`pr-build.yml` has **no** workflow-level `env:` block today and hardcodes `go-version: '1.24'` / `node-version: '20'` inline in both jobs. Add **only** `WAILS_VERSION`. Harmonising `GO_VERSION`/`NODE_VERSION` into the env block is explicitly out of scope (design §12) — do not do it. A workflow-level `env` is visible to `run:` steps in every job, so one declaration covers both `build` and `lint`.

**Files:**
- Modify: `.github/workflows/pr-build.yml` — new top-level `env:` block; `build` job's `Install Wails`; `lint` job's `Install Wails`.

**Interfaces:**
- Consumes: `.github/scripts/verify-wails-version.sh` (Task 2), and the exact declaration shape from Task 3.
- Produces: nothing downstream beyond the greps in Task 7.

- [ ] **Step 1: Add the workflow-level `env` block**

Insert between the `concurrency:` block and `jobs:`:

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

env:
  # Kept in step with github.com/wailsapp/wails/v3 in go.mod by the Renovate
  # custom manager in .github/renovate.json, and asserted equal in CI by the
  # "Verify Wails CLI version matches go.mod" steps below.
  WAILS_VERSION: 'v3.0.0-alpha.24'

jobs:
```

- [ ] **Step 2: Rewrite the `build` job's install step**

In the `build` job (`runs-on: windows-latest`), the steps run `Install Task` → `Install Wails` → `Verify Go modules`. Replace:

```yaml
    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24
```

with:

```yaml
    # Runs before `go mod tidy` below: tidy can re-resolve the module graph
    # mid-run, which would mask the drift this asserts against.
    - name: Verify Wails CLI version matches go.mod
      shell: bash
      run: bash .github/scripts/verify-wails-version.sh

    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@${{ env.WAILS_VERSION }}
```

- [ ] **Step 3: Rewrite the `lint` job's install step**

In the `lint` job (`runs-on: ubuntu-latest`), the steps run `Setup Node.js` → `Download Go modules` → `Install Wails`. Replace:

```yaml
    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24
```

with:

```yaml
    - name: Verify Wails CLI version matches go.mod
      shell: bash
      run: bash .github/scripts/verify-wails-version.sh

    - name: Install Wails
      run: go install github.com/wailsapp/wails/v3/cmd/wails3@${{ env.WAILS_VERSION }}
```

`shell: bash` is redundant on `ubuntu-latest` (it is already the default) but is kept so all three call sites are byte-identical and a future runner change cannot silently alter one of them.

- [ ] **Step 4: Verify the counts**

```bash
grep -c 'WAILS_VERSION' .github/workflows/pr-build.yml
grep -c 'v3\.0\.0-alpha\.24' .github/workflows/pr-build.yml
grep -c 'verify-wails-version.sh' .github/workflows/pr-build.yml
```

Expected: **3** (the `env` declaration plus two `${{ env.WAILS_VERSION }}` install references — the comment does not repeat the name), **1** (the declaration only), **2** (one assertion step per job).

- [ ] **Step 5: Verify structure with a parser, not by eye**

```bash
python3 - <<'EOF'
import yaml
wf = yaml.safe_load(open('.github/workflows/pr-build.yml'))
assert wf['env']['WAILS_VERSION'] == 'v3.0.0-alpha.24', wf.get('env')
for job in ('build', 'lint'):
    steps = wf['jobs'][job]['steps']
    names = [s.get('name') for s in steps]
    i = names.index('Verify Wails CLI version matches go.mod')
    j = names.index('Install Wails')
    assert i < j, (job, names)
    assert steps[i]['shell'] == 'bash', (job, steps[i])
    assert steps[i]['run'].strip() == 'bash .github/scripts/verify-wails-version.sh', (job, steps[i])
    assert '${{ env.WAILS_VERSION }}' in steps[j]['run'], (job, steps[j])
    if 'Verify Go modules' in names:
        assert i < names.index('Verify Go modules'), (job, names)
print('pr-build.yml structure OK')
EOF
```

Expected: `pr-build.yml structure OK`.

- [ ] **Step 6: Assert the repo-wide literal count is now zero**

This is the PRD's acceptance criterion, stated as a grep:

```bash
grep -rc 'v3\.0\.0-alpha\.24' .github/workflows/
```

Expected: both files report **1** — the `WAILS_VERSION` declaration. The criterion's "returns 0" refers to `go install ...wails3@v3.0.0-alpha.24` literals, so verify that shape specifically:

```bash
grep -rn 'wails3@v3\.0\.0-alpha' .github/workflows/ ; echo "exit=$?"
```

Expected: no output, `exit=1` (grep found nothing).

- [ ] **Step 7: Commit**

```bash
git add .github/workflows/pr-build.yml
git commit -m "$(cat <<'EOF'
ci(pr-build): single-source the wails3 CLI version and assert it

Adds a workflow-level env block carrying WAILS_VERSION only (GO_VERSION and
NODE_VERSION stay inline — out of scope) and replaces both hardcoded CLI
literals, in the build and lint jobs. Each job asserts the CLI and library
agree before installing.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Task 5: The Renovate configuration

The whole policy in one file. Rule order is load-bearing: Renovate evaluates `packageRules` top to bottom and **later matches override earlier ones**, so the array reads "group and automerge these things … except majors … except Wails."

**Files:**
- Create: `.github/renovate.json`

**Interfaces:**
- Consumes: the `WAILS_VERSION: 'v3.0.0-alpha.24'` declaration shape written in Tasks 3 and 4 — the `customManagers[0].matchStrings` regex must match it.
- Produces: nothing consumed by other tasks; Task 6 tests the regex against the real files.

### Two corrections to the design's proposed config

Both must be applied. Note them in the implementation report.

1. **`tailwindcss` is a `devDependency` in this repo, not a `dependency`** (`frontend/package.json`: `devDependencies` holds `tailwindcss`, `@tailwindcss/vite`, `typescript`, `vite`, `@vitejs/plugin-react`, `@types/*`, `postcss`, `autoprefixer`). The design's FR-10 rule scopes itself with `"matchDepTypes": ["dependencies"]`, which would never match `tailwindcss` — so the devDependency automerge rule above it would automerge a Tailwind minor, exactly the outcome FR-10 exists to prevent. **Fix:** drop `matchDepTypes` from the UI-critical rule so it matches on package name regardless of dependency type, and add `@tailwindcss/vite` (the build plugin ships Tailwind's behaviour changes alongside the core package).
2. **The design's "frontend tooling" group lists ESLint packages that are not in this repo** (`eslint`, `eslint-**`, `@typescript-eslint/**` — `frontend/package.json` has no ESLint at all; the lint job runs `gofmt`, `go vet`, and `npx tsc --noEmit`). Non-matching entries in `matchPackageNames` are harmless no-ops, and keeping them means the group already works if ESLint is added later. **Keep them**, but do not add a lint script or an ESLint dependency — that would violate the no-dependency-changes constraint.

- [ ] **Step 1: Write the config**

Create `.github/renovate.json` with exactly this content. It is strict JSON — no comments, no trailing commas. Every rule's `description` is the documentation.

```json
{
  "$schema": "https://docs.renovatebot.com/renovate-schema.json",
  "extends": ["config:recommended"],
  "timezone": "America/New_York",
  "schedule": ["before 6am on monday"],
  "dependencyDashboard": true,
  "prConcurrentLimit": 5,
  "prHourlyLimit": 2,
  "enabledManagers": ["gomod", "npm", "github-actions", "custom.regex"],
  "platformAutomerge": false,
  "automergeType": "pr",
  "customManagers": [
    {
      "customType": "regex",
      "description": "Keep WAILS_VERSION in the workflows in step with github.com/wailsapp/wails/v3 in go.mod, so the CLI and library bump in one PR",
      "managerFilePatterns": ["/^\\.github/workflows/[^/]+\\.ya?ml$/"],
      "matchStrings": ["WAILS_VERSION:\\s*['\"]?(?<currentValue>v[0-9][^'\"\\s]*)['\"]?"],
      "depNameTemplate": "github.com/wailsapp/wails/v3",
      "datasourceTemplate": "go",
      "versioningTemplate": "semver"
    }
  ],
  "packageRules": [
    {
      "description": "Group Go module updates into one PR; the Wails rule at the end of this array pulls Wails back out into its own",
      "matchManagers": ["gomod"],
      "groupName": "go dependencies"
    },
    {
      "description": "Group GitHub Actions updates into one PR",
      "matchManagers": ["github-actions"],
      "groupName": "github actions"
    },
    {
      "description": "Group Radix UI primitives; they release in lockstep",
      "matchPackageNames": ["@radix-ui/**"],
      "groupName": "radix-ui"
    },
    {
      "description": "Group dnd-kit packages; core, sortable and utilities are version-coupled",
      "matchPackageNames": ["@dnd-kit/**"],
      "groupName": "dnd-kit"
    },
    {
      "description": "Group the frontend build and type tooling",
      "matchPackageNames": [
        "typescript",
        "vite",
        "@vitejs/plugin-react",
        "@types/**",
        "eslint",
        "eslint-**",
        "@typescript-eslint/**",
        "postcss",
        "autoprefixer"
      ],
      "groupName": "frontend tooling"
    },
    {
      "description": "Automerge Actions bumps: a deprecated runner action is what broke main before, and CI genuinely verifies these",
      "matchManagers": ["github-actions"],
      "matchUpdateTypes": ["digest", "patch", "minor"],
      "automerge": true
    },
    {
      "description": "Automerge devDependency patch and minor updates: tsc and npm run build genuinely verify the frontend toolchain",
      "matchManagers": ["npm"],
      "matchDepTypes": ["devDependencies"],
      "matchUpdateTypes": ["patch", "minor"],
      "automerge": true
    },
    {
      "description": "Automerge runtime npm patch updates, batched into a single PR",
      "matchManagers": ["npm"],
      "matchDepTypes": ["dependencies"],
      "matchUpdateTypes": ["patch"],
      "groupName": "npm patch updates",
      "automerge": true
    },
    {
      "description": "Never automerge the packages carrying UI behaviour: there is no frontend test runner, and tsc cannot catch a drag-and-drop or layout regression. Not scoped by depType, because tailwindcss is a devDependency here and would otherwise fall through to the devDependency automerge rule above",
      "matchManagers": ["npm"],
      "matchUpdateTypes": ["minor"],
      "matchPackageNames": [
        "react",
        "react-dom",
        "tailwindcss",
        "@tailwindcss/vite",
        "@dnd-kit/**"
      ],
      "automerge": false
    },
    {
      "description": "Every major update in every manager is a human decision",
      "matchUpdateTypes": ["major"],
      "automerge": false
    },
    {
      "description": "Wails v3 is pre-1.0 and its API changes between alphas; CI cannot verify the tray, window state, or process launch. Last in this array on purpose, so it overrides every rule above: own PR, never automerged, and prereleases are followed explicitly",
      "matchPackageNames": [
        "github.com/wailsapp/wails/v3",
        "github.com/wailsapp/wails/v3/**"
      ],
      "groupName": "wails v3",
      "automerge": false,
      "ignoreUnstable": false,
      "respectLatest": false,
      "addLabels": ["wails-alpha"],
      "prBodyNotes": [
        "⚠️ **Manual Windows check required before merge.** CI proves only that this compiles and unit tests pass. Verify on Windows: the tray icon renders, the window opens and restores, and launching an installation works. See CLAUDE.md, \"Platform Reality\".",
        "This PR should also bump `WAILS_VERSION` in both workflow files. If it does not, the `Verify Wails CLI version matches go.mod` step will fail — fix it by editing `WAILS_VERSION`, not by weakening the check."
      ]
    }
  ]
}
```

- [ ] **Step 2: Verify it is valid JSON before invoking anything heavier**

```bash
python3 -c "import json; json.load(open('.github/renovate.json')); print('JSON OK')"
```

Expected: `JSON OK`.

- [ ] **Step 3: Run the Renovate config validator**

```bash
npx --yes --package renovate -- renovate-config-validator .github/renovate.json
```

Expected: output ends with `Config validated successfully` and reports **no errors and no warnings**. A malformed config is silently ignored by the bot, which looks exactly like "Renovate isn't set up yet" — so a warning here is a failure, not a note.

If the validator flags `managerFilePatterns`, `matchPackageNames` globs, or `custom.regex`, do **not** guess a replacement key. Fetch `https://docs.renovatebot.com/renovate-schema.json` and read the current key name, then fix and re-run. Record the schema key you changed in the report.

If `npx` cannot reach the network from this environment, that is a **blocker for this step, not a reason to skip it**. Report it explicitly as an unverified acceptance criterion rather than committing an unvalidated config silently.

- [ ] **Step 4: Assert the rule ordering programmatically**

Ordering is the single most common way a Renovate config does the opposite of its author's intent. Check it, do not eyeball it:

```bash
python3 - <<'EOF'
import json
cfg = json.load(open('.github/renovate.json'))
rules = cfg['packageRules']
def idx(pred):
    return next(i for i, r in enumerate(rules) if pred(r))
wails = idx(lambda r: 'github.com/wailsapp/wails/v3' in r.get('matchPackageNames', []))
major = idx(lambda r: r.get('matchUpdateTypes') == ['major'])
ui    = idx(lambda r: 'react' in r.get('matchPackageNames', []))
gomod = idx(lambda r: r.get('groupName') == 'go dependencies')
assert wails == len(rules) - 1, f'wails rule must be last, is {wails} of {len(rules)}'
assert gomod < wails and major < wails and ui < major, (gomod, ui, major, wails)
assert rules[wails]['automerge'] is False
assert rules[wails]['ignoreUnstable'] is False
assert rules[wails]['respectLatest'] is False
assert rules[wails]['addLabels'] == ['wails-alpha']
assert rules[wails]['groupName'] == 'wails v3'
assert rules[major]['automerge'] is False
assert 'matchDepTypes' not in rules[ui], 'UI rule must not be depType-scoped; tailwindcss is a devDependency'
assert 'tailwindcss' in rules[ui]['matchPackageNames']
assert all('description' in r for r in rules), 'every rule needs a description'
assert set(cfg['enabledManagers']) == {'gomod', 'npm', 'github-actions', 'custom.regex'}
assert cfg['platformAutomerge'] is False and cfg['automergeType'] == 'pr'
assert cfg['prConcurrentLimit'] == 5 and cfg['prHourlyLimit'] == 2
assert cfg['dependencyDashboard'] is True
assert cfg['timezone'] == 'America/New_York'
assert cfg['schedule'] == ['before 6am on monday']
print('renovate.json policy OK')
EOF
```

Expected: `renovate.json policy OK`.

- [ ] **Step 5: Commit**

```bash
git add .github/renovate.json
git commit -m "$(cat <<'EOF'
ci: add Renovate configuration

Automerges what CI genuinely verifies — Actions digest/patch/minor, npm
devDependency patch/minor, and batched runtime patches — and forces a human
decision on every major, on the UI-behaviour packages, and on Wails v3.

The Wails rule is last in packageRules so it overrides every group and
automerge rule above it, and sets ignoreUnstable/respectLatest false: alphas
share a 3.0.0 base today, but the stock filter would silently stop producing
PRs the moment that base moves. enabledManagers includes custom.regex, without
which the WAILS_VERSION manager would never run.

platformAutomerge is false because main has no required status checks; GitHub
would otherwise merge before CI started.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Task 6: Prove the custom manager's regex matches the real files

The custom manager is the piece with no validator coverage: `renovate-config-validator` checks that `matchStrings` is a string array, not that it matches anything. If the regex misses, FR-17 fails silently and the CLI drifts on the next Wails bump — the exact failure this task exists to prevent.

**Files:**
- Test: no file created; this is a verification task against `.github/renovate.json`, `.github/workflows/main-build.yml`, and `.github/workflows/pr-build.yml`.

**Interfaces:**
- Consumes: `customManagers[0].matchStrings[0]` from Task 5, and the workflow declarations from Tasks 3 and 4.
- Produces: evidence for the acceptance criterion "a custom manager keeps `WAILS_VERSION` in step with `github.com/wailsapp/wails/v3`."

- [ ] **Step 1: Run the manager's own regex against both workflows**

Renovate's regex engine (RE2) and Python's `re` differ on exotic constructs, but this pattern uses only character classes, a named group, and optional quotes — all identical in both. That makes Python a fair proxy:

```bash
python3 - <<'EOF'
import json, re
cfg = json.load(open('.github/renovate.json'))
cm = cfg['customManagers'][0]
pattern = re.compile(cm['matchStrings'][0])
file_re = re.compile(r'^\.github/workflows/[^/]+\.ya?ml$')
found = {}
for path in ('.github/workflows/main-build.yml', '.github/workflows/pr-build.yml'):
    assert file_re.match(path), f'managerFilePatterns would not select {path}'
    hits = pattern.findall(open(path).read())
    found[path] = hits
    assert len(hits) == 1, f'{path}: expected exactly 1 match, got {hits}'
    assert hits[0] == 'v3.0.0-alpha.24', f'{path}: captured {hits[0]!r}'
assert cm['depNameTemplate'] == 'github.com/wailsapp/wails/v3'
assert cm['datasourceTemplate'] == 'go'
assert cm['versioningTemplate'] == 'semver'
print('custom manager matches both workflows:', found)
EOF
```

Expected: exactly one capture per file, each equal to `v3.0.0-alpha.24`.

Note the `managerFilePatterns` value in the config is the regex wrapped in slashes (`"/^\\.github/workflows/[^/]+\\.ya?ml$/"`); the check above strips the delimiters and tests the inner pattern.

- [ ] **Step 2: Prove the regex is discriminating, not a wildcard**

A pattern that matches everything is not a pattern. Confirm it rejects near-misses:

```bash
python3 - <<'EOF'
import json, re
pattern = re.compile(json.load(open('.github/renovate.json'))['customManagers'][0]['matchStrings'][0])
should_match = [
    "  WAILS_VERSION: 'v3.0.0-alpha.24'",
    '  WAILS_VERSION: "v3.0.0-alpha.25"',
    '  WAILS_VERSION: v3.1.0',
]
should_not_match = [
    '  GO_VERSION: \'1.24\'',
    '  WAILS_VERSION_SUFFIX_UNSET:',
    '  NODE_VERSION: \'20\'',
    '  WAILS_VERSION: \'\'',
]
for s in should_match:
    assert pattern.search(s), f'should have matched: {s!r}'
for s in should_not_match:
    assert not pattern.search(s), f'should NOT have matched: {s!r}'
print('regex is discriminating')
EOF
```

Expected: `regex is discriminating`.

If `WAILS_VERSION: ''` matches, the regex would hand Renovate an empty `currentValue`. Tighten it and re-run both steps.

- [ ] **Step 3: Confirm the Wails package rule captures the custom manager's dependency**

The custom manager emits `depName: github.com/wailsapp/wails/v3`, identical to the `gomod` dependency's name. That shared name is what pulls the `go.mod` bump and the `WAILS_VERSION` bump into one PR under `groupName: "wails v3"` — FR-17's actual goal.

```bash
python3 - <<'EOF'
import json
cfg = json.load(open('.github/renovate.json'))
dep = cfg['customManagers'][0]['depNameTemplate']
wails_rule = cfg['packageRules'][-1]
assert dep in wails_rule['matchPackageNames'], (dep, wails_rule['matchPackageNames'])
assert wails_rule['groupName'] == 'wails v3'
print(f'{dep} from the custom manager falls under the wails v3 rule')
EOF
```

Expected: the confirmation line.

- [ ] **Step 4: No commit**

This task creates no files. If Steps 1–3 forced an edit to `.github/renovate.json`, re-run Task 5 Steps 2–4 and amend:

```bash
git add .github/renovate.json && git commit --amend --no-edit
```

Otherwise record PASS and move on.

---

## Task 7: Document the policy in `README.md`

**Files:**
- Modify: `README.md` — new `## Dependency Updates` section, placed between `## Contributing` and `## License`.

**Interfaces:**
- Consumes: the policy defined in Task 5.
- Produces: nothing downstream.

`CLAUDE.md` stays untouched — the maintainer chose `README.md` as the home for this note.

- [ ] **Step 1: Insert the section**

`README.md` currently ends `## Contributing` → `### Development Guidelines` → `## License` → `## Support`. Insert this immediately **before** `## License`:

```markdown
## Dependency Updates

Dependencies are managed by [Renovate](https://docs.renovatebot.com/), configured
in `.github/renovate.json`. It opens PRs against `go.mod`, `frontend/package.json`,
and the GitHub Actions workflows on a weekly schedule (Monday before 6am, US
Eastern), tracked on the repository's dependency dashboard issue.

**Merges itself once CI is green:**

- GitHub Actions digest, patch, and minor bumps.
- npm `devDependencies` patch and minor bumps.
- npm runtime patch bumps, batched into a single PR.

**Always waits for a human:**

- Every major version bump, in every ecosystem.
- Minor bumps to `react`, `react-dom`, `tailwindcss`, `@tailwindcss/vite`, and
  `@dnd-kit/*`. There is no frontend test runner — `tsc` will not catch a
  drag-and-drop or layout regression.
- **Any `github.com/wailsapp/wails/v3` bump.** These arrive labelled
  `wails-alpha` in their own PR. Wails v3 is pre-1.0 and its API changes between
  alpha releases. CI proves only that the code compiles and the unit tests pass;
  it cannot tell you whether the tray icon renders, the window opens and
  restores, or an installation actually launches. **Check those three things on
  Windows before merging.**

### `WAILS_VERSION` and `go.mod` must agree

The `wails3` CLI generates the TypeScript bindings and the Windows `.syso`
resource; `go.mod` pins the `wails/v3` library the binary compiles against. If
they disagree you get bindings from one alpha against a binary from another.

The CLI version lives in exactly one place per workflow — the `WAILS_VERSION`
entry in the `env:` block of `.github/workflows/main-build.yml` and
`.github/workflows/pr-build.yml`. Every `go install ...wails3@` line references
it, a Renovate custom manager bumps it in the same PR as the `go.mod`
requirement, and `.github/scripts/verify-wails-version.sh` fails the build on a
mismatch or on an empty value.

If you bump Wails by hand, change `go.mod` **and** both `WAILS_VERSION` entries.
CI will stop you if you forget.

### Known gap

`@wailsio/runtime` is pinned to `"latest"` in `frontend/package.json`. Renovate
cannot manage a dist-tag range, so that package gets no update PRs and no
dashboard entry — it floats whenever `npm ci` regenerates the lockfile, and
nothing asserts it matches the Wails release the Go side uses. Pinning it to an
explicit version is tracked as separate work.
```

- [ ] **Step 2: Verify placement and content**

```bash
grep -n '^## ' README.md | tail -6
grep -c 'wails-alpha\|WAILS_VERSION\|@wailsio/runtime' README.md
```

Expected: `## Dependency Updates` appears between `## Contributing` and `## License`; the second command returns a non-zero count covering all three markers.

- [ ] **Step 3: Confirm `CLAUDE.md` was not touched**

```bash
git status --short CLAUDE.md; echo "exit=$?"
```

Expected: no output (`CLAUDE.md` is unmodified).

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "$(cat <<'EOF'
docs: document the dependency update policy

States what automerges, that a Wails bump needs a manual Windows check of the
tray, window state and launch before merge, that WAILS_VERSION and go.mod are
asserted equal in CI, and that @wailsio/runtime is pinned to "latest" and so
sits outside Renovate's reach.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Task 8: Whole-change verification and the acceptance-criteria sweep

Nothing here is new work. This is the gate that turns "I wrote the files" into evidence, run against the final tree.

**Files:**
- Modify: none.

**Interfaces:**
- Consumes: everything from Tasks 1–7.
- Produces: the evidence block that goes in the implementation report and, later, in the PR body.

- [ ] **Step 1: Confirm the constraint that no product code changed**

```bash
git diff --name-only origin/main...HEAD
```

Expected: only `docs/tasks/task-002-renovate-dependency-config/*`, `.github/renovate.json`, `.github/scripts/verify-wails-version.sh`, `.github/workflows/main-build.yml`, `.github/workflows/pr-build.yml`, `README.md`.

```bash
git diff --name-only origin/main...HEAD | grep -E '\.(go|ts|tsx)$|^frontend/|^go\.(mod|sum)$' ; echo "exit=$?"
```

Expected: no output, `exit=1`. Any hit here violates a global constraint — stop and report.

- [ ] **Step 2: Re-run every local check against the final tree**

```bash
set -e
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/main-build.yml')); yaml.safe_load(open('.github/workflows/pr-build.yml')); print('YAML OK')"
python3 -c "import json; json.load(open('.github/renovate.json')); print('JSON OK')"
npx --yes --package renovate -- renovate-config-validator .github/renovate.json
grep -rn 'wails3@v3\.0\.0-alpha' .github/workflows/ || echo "no CLI literals remain"
WAILS_VERSION=v3.0.0-alpha.24 bash .github/scripts/verify-wails-version.sh
WAILS_VERSION=v3.0.0-alpha.23 bash .github/scripts/verify-wails-version.sh && echo "BUG: should have failed" || echo "correctly rejects a mismatch"
```

Expected, in order: `YAML OK`, `JSON OK`, validator success with no warnings, `no CLI literals remain`, `Wails CLI and library agree: v3.0.0-alpha.24`, `correctly rejects a mismatch`.

- [ ] **Step 3: Go build still compiles (nothing here should touch it, so prove it)**

```bash
go build ./... && echo "BUILD OK"
```

Expected: `BUILD OK`. This is a cheap control: if it fails, something outside the intended scope changed. Windows-only packages behind build tags are excluded on Linux, which is expected — this is a smoke check, not the platform verification.

- [ ] **Step 4: Push and open the PR**

Per `CLAUDE.md`, run the code-review step **before** opening the PR — do not skip it because the change looks small.

```bash
git push -u origin task-002-renovate-dependency-config
```

Then open the PR with a body that states: the three literals are gone, the assertion is proven discriminating locally (paste the Step 2 output), the config validates clean, and **no dependency was bumped**. End the PR body with:

```
🤖 Generated with [Claude Code](https://claude.com/claude-code)
```

- [ ] **Step 5: Read the CI run, do not just check that it is green**

This is the only proof that `${{ env.WAILS_VERSION }}` actually expands inside a `run:` step on both runner OSes — the silent-empty-string failure the design's NFR-2 names. A skipped step is also green.

For each of the three jobs (`pr-build` / `build` on Windows, `pr-build` / `lint` on Ubuntu, and `main-build` after merge), open the `Verify Wails CLI version matches go.mod` step's log and confirm it printed:

```
Wails CLI and library agree: v3.0.0-alpha.24
```

If a step shows as skipped, or its log is empty, the step did not run — that is a failure, not a pass.

- [ ] **Step 6: Record the two post-merge checks that cannot be closed now**

Add these to the PR description as unchecked items. They depend on the maintainer enabling the Renovate GitHub App, which is outside this repo (PRD Open Question 1) and outside this task's scope:

1. **Prerelease handling actually works** (PRD acceptance criterion, "verified, not assumed"). On the dependency dashboard, `github.com/wailsapp/wails/v3` must appear either with a pending update to the newest published alpha or explicitly as up to date against it. If it shows neither, `ignoreUnstable: false` is not taking effect and the most important dependency in the repo is getting no PRs at all.
2. **No onboarding PR was opened** (PRD Open Question 2). Because `.github/renovate.json` is committed first, Renovate should detect existing config and skip onboarding. Confirm on the first run rather than assuming.

---

## Out of Scope

Recorded so their absence reads as a decision. Do not implement any of these:

- Enabling the Renovate GitHub App on `Chronicle20/atlas-tray` (a maintainer account action; the config is inert until then).
- Self-hosting Renovate in Actions.
- Automating `GO_VERSION`, `NODE_VERSION`, or the `go 1.24.0` toolchain line.
- Harmonising `pr-build.yml`'s inline `go-version`/`node-version` into the new `env` block.
- Branch protection or required status checks (the `platformAutomerge: false` decision depends on their absence).
- Bumping **any** dependency, including `softprops/action-gh-release@v2 → v3`.
- Pinning `@wailsio/runtime` off `latest` — documented as a known gap in Task 7, deferred to its own task.
- Changing `go mod tidy && go mod verify` to `go mod download && go mod verify` (PRD Open Question 4).
- `minimumReleaseAge`: deliberately unset. Combined with a weekly schedule it would delay updates by up to two weeks for no clear benefit at this scale.
