#!/usr/bin/env bash
# Each spec starts its own loopback host and disposable database.
set -euo pipefail
cd "$(dirname "$0")/.."
binary="${WGJX_BIN:-./release/wgjx-linux-amd64}"
if [[ ! -x "$binary" ]]; then
  echo "找不到主机程序 $binary，请先执行 ./scripts/build.sh" >&2
  exit 1
fi
if (( $# == 0 )); then
  set -- accounts demo sizes render brief progress outlook chart signals layers placement layout home claims expansion exchange approach flank protection front replay duel fronts alerts line pilot recon operation defense mech relics islands records honor spotlight roster steward special queue return connection stream pact
fi
for scenario in "$@"; do
  if [[ ! "$scenario" =~ ^[a-z][a-z0-9-]*$ || ! -f "tests/$scenario.mjs" || "$scenario" == harness ]]; then
    echo "找不到测试 $scenario" >&2
    exit 2
  fi
  printf '\n[%s] %s\n' "$(date +%T)" "$scenario"
  node "tests/$scenario.mjs" "$binary"
done
