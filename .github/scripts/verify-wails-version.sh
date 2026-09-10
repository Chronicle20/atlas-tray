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
