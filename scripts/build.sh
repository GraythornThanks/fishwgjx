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
export CGO_ENABLED=0 GOARCH=amd64
GOOS=linux go build -trimpath -ldflags="-s -w" -o release/wgjx-linux-amd64 .
GOOS=windows go build -trimpath -ldflags="-s -w" -o release/wgjx.exe .
(cd release && sha256sum wgjx-linux-amd64 wgjx.exe > SHA256SUMS)
