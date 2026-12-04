#!/usr/bin/env bash
# Copies the contracts the bridge embeds from bms-bridge-evals at the pinned
# version (.evals-version). With --check, fails if the copies differ instead.
set -euo pipefail
cd "$(dirname "$0")/.."
pin="$(tr -d '[:space:]' < .evals-version)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
git -C "$tmp" init -q
git -C "$tmp" fetch -q --depth 1 https://github.com/mikeyb20/bms-bridge-evals "$pin"
fail=0
for f in device-map.schema.json webhook-event.schema.json bridge-status.openapi.yaml; do
  git -C "$tmp" show "FETCH_HEAD:contracts/$f" > "$tmp/$f"
  dst="internal/contract/schemas/$f"
  if [ "${1:-}" = "--check" ]; then
    cmp -s "$tmp/$f" "$dst" || { echo "FAIL: $dst differs from evals $pin contracts/$f"; fail=1; }
  else
    cp "$tmp/$f" "$dst"; echo "synced $dst from evals $pin"
  fi
done
[ "$fail" -eq 0 ] && [ "${1:-}" = "--check" ] && echo "ok: embedded contracts match evals $pin"
exit "$fail"
