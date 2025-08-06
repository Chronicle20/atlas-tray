# Branch Protection Setup

To enable proper CI/CD workflow protection, configure the following branch protection rules for the `main` branch:

## GitHub Settings → Branches → Branch Protection Rules

### Rule Configuration:
- **Branch name pattern**: `main` (or `master` if using master branch)

### Protection Settings:
- ✅ **Require a pull request before merging**
  - ✅ Require approvals: 1
  - ✅ Dismiss stale PR approvals when new commits are pushed
  - ✅ Require review from code owners (if CODEOWNERS file exists)

- ✅ **Require status checks to pass before merging**
  - ✅ Require branches to be up to date before merging
  - **Required status checks**:
    - `Test and Build` (from CI workflow)

- ✅ **Require conversation resolution before merging**

- ✅ **Restrict pushes that create files larger than 100 MB**

### Additional Recommendations:
- ✅ **Include administrators** (applies rules to admin users too)
- ✅ **Allow force pushes** (disabled for safety)
- ✅ **Allow deletions** (disabled for safety)

## Manual Setup Steps:
1. Go to repository **Settings** → **Branches**
2. Click **Add rule**
3. Enter branch name pattern: `main`
4. Configure settings as listed above
5. Click **Create** to save the rule

This ensures all code changes go through the CI pipeline and peer review process before being merged into the main branch.