#!/usr/bin/env bash
# Asserts that the wails3 CLI version pinned as WAILS_VERSION in the calling
# workflow, the @wailsio/runtime version locked in frontend/package-lock.json,
# and the github.com/wailsapp/wails/v3 library version resolved from go.mod all
# agree. The CLI generates the TypeScript bindings and the .syso resource; the
# library is what the binary compiles against; the npm runtime is the JS half of
# the same IPC protocol. Nothing else in the repo forces them to agree.
#
# The npm half is not cosmetic. alpha.66 resolved a binding call only when Go
# invoked window._wails.callResultHandler via ExecJS; beta.20 returns the result
# in the HTTP response and never calls that handler. Pairing them leaves every
# bound-method promise pending forever - the request succeeds, nothing rejects,
# and the UI hangs on its first loading state with no error anywhere. That
# shipped in a release build because package.json said "latest" while the
# lockfile - which `npm ci` actually installs - still held alpha.66.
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

mod_version="$(go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' github.com/wailsapp/wails/v3)"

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

# The npm side. Read the lockfile, not package.json: `npm ci` installs what the
# lockfile pins, so the lockfile is the only version that ever reaches a build.
# node is guaranteed here - every job that runs this script does actions/setup-node
# beforehand.
lock_file="frontend/package-lock.json"
pkg_file="frontend/package.json"

for f in "$lock_file" "$pkg_file"; do
  if [ ! -f "$f" ]; then
    echo "::error::$f not found; cannot verify the @wailsio/runtime version. Run this script from the repository root."
    exit 1
  fi
done

runtime_version="$(node -e '
  const lock = require(process.argv[1].startsWith("/") ? process.argv[1] : "./" + process.argv[1]);
  const pkg = (lock.packages || {})["node_modules/@wailsio/runtime"];
  process.stdout.write(pkg && pkg.version ? pkg.version : "");
' "$lock_file")"

if [ -z "$runtime_version" ]; then
  echo "::error::@wailsio/runtime is not present in $lock_file."
  exit 1
fi

# go.mod versions carry a leading v; npm versions do not.
if [ "v$runtime_version" != "$mod_version" ]; then
  echo "::error::Wails runtime drift: $lock_file locks @wailsio/runtime $runtime_version but go.mod resolves $mod_version."
  echo "These are two halves of one IPC protocol. A mismatch does not fail the build - it hangs the UI at runtime."
  echo "Fix by pinning @wailsio/runtime in frontend/package.json to ${mod_version#v} and refreshing the lockfile."
  exit 1
fi

# An exact pin, so that `npm install` on a developer machine cannot silently
# re-resolve the runtime out from under go.mod the way "latest" did.
declared_spec="$(node -e '
  const pkg = require(process.argv[1].startsWith("/") ? process.argv[1] : "./" + process.argv[1]);
  const deps = Object.assign({}, pkg.devDependencies, pkg.dependencies);
  process.stdout.write(deps["@wailsio/runtime"] || "");
' "$pkg_file")"

if [ "$declared_spec" != "$runtime_version" ]; then
  echo "::error::$pkg_file declares @wailsio/runtime as '$declared_spec'; it must be the exact version $runtime_version."
  exit 1
fi

echo "Wails npm runtime agrees: $runtime_version"
