#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
pnpm --dir web install --frozen-lockfile --ignore-scripts
pnpm --dir web run typecheck
pnpm --dir web run build
touch web/dist/.keep
go test -count=1 ./...
go vet ./...
mkdir -p release
# Smoke-test the complete pair before replacing a known-good release.
bundle="$(mktemp -d "$PWD/release/.wgjx-build-XXXXXXXX")"
trap 'rm -rf -- "$bundle"' EXIT
CGO_ENABLED=0 GOARCH=amd64 GOOS=linux go build -trimpath -ldflags="-s -w" -o "$bundle/wgjx-linux-amd64" .
CGO_ENABLED=0 GOARCH=amd64 GOOS=windows go build -trimpath -ldflags="-s -w" -o "$bundle/wgjx.exe" .
go run ./scripts/winpack "$bundle"
WGJX_RELEASE_DIR="$bundle" go test -count=1 -run '^TestPackagedHost$' .
(cd "$bundle" && sha256sum wgjx-linux-amd64 wgjx.exe wgjx-windows-x64.zip > SHA256SUMS)
mv -f "$bundle"/{wgjx-linux-amd64,wgjx.exe,wgjx-windows-x64.zip,SHA256SUMS} release/
