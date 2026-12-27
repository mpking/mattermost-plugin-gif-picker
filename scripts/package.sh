#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "${SCRIPT_DIR}/.." && pwd)"
cd "${REPO_ROOT}"

if ! command -v go >/dev/null 2>&1; then
    echo "Error: go is required but was not found in PATH." >&2
    exit 1
fi

if ! command -v npm >/dev/null 2>&1; then
    echo "Error: npm is required but was not found in PATH." >&2
    exit 1
fi

echo "==> Applying plugin manifest"
make apply

echo "==> Running Go vet and tests"
go vet ./server/... ./build/...
go test -race ./server/... ./build/...

if [ ! -d webapp/node_modules ]; then
    echo "==> Installing webapp dependencies (npm ci)"
    (cd webapp && npm ci)
fi

echo "==> Running webapp typecheck, lint, and tests"
(cd webapp && npm run check-types && npm run lint && npm test)

echo "==> Building plugin bundle"
make dist GO_BUILD_FLAGS='-ldflags "-s -w"'

PLUGIN_ID="$(./build/bin/manifest id)"
PLUGIN_VERSION="$(./build/bin/manifest version)"
BUNDLE_REL="dist/${PLUGIN_ID}-${PLUGIN_VERSION}.tar.gz"
BUNDLE_PATH="${REPO_ROOT}/${BUNDLE_REL}"

if [ ! -f "${BUNDLE_PATH}" ]; then
    echo "Error: expected plugin bundle not found at ${BUNDLE_PATH}" >&2
    exit 1
fi

echo "Plugin bundle ready: ${BUNDLE_PATH} (repo-relative: ${BUNDLE_REL})"
