#!/usr/bin/env bash
# Fails if any place that pins the evals version disagrees with .evals-version.
# The pin decides which evals gate this repo's PRs; it is CODEOWNERS-protected
# (Michael), and this check stops a pin changing in one place but not another.
set -euo pipefail
cd "$(dirname "$0")/.."

pin="$(tr -d '[:space:]' < .evals-version)"
[ -n "$pin" ] || { echo "FAIL: .evals-version is empty"; exit 1; }
fail=0

check() { # file, description, extracted values...
  local file="$1" what="$2"; shift 2
  if [ "$#" -eq 0 ]; then echo "FAIL: $file: no $what found"; fail=1; return; fi
  for v in "$@"; do
    if [ "$v" != "$pin" ]; then echo "FAIL: $file: $what is $v, .evals-version is $pin"; fail=1; fi
  done
}

wf=.github/workflows/evals.yml
mapfile -t uses < <(grep -v "^[[:space:]]*#" "$wf" | grep -oE 'mikeyb20/bms-bridge-evals/\.github/workflows/run-evals\.yml@[^[:space:]]+' | sed 's/.*@//')
check "$wf" "run-evals.yml ref" "${uses[@]}"
mapfile -t refs < <(grep -v "^[[:space:]]*#" "$wf" | grep -oE 'evals_ref:[[:space:]]*[^[:space:]#]+' | sed -E 's/evals_ref:[[:space:]]*//')
check "$wf" "evals_ref" "${refs[@]}"

dc=docker-compose.yml
mapfile -t ctx < <(grep -v "^[[:space:]]*#" "$dc" | grep -oE 'github\.com/mikeyb20/bms-bridge-evals\.git#[^[:space:]]+' | sed 's/.*#//')
mapfile -t img < <(grep -v "^[[:space:]]*#" "$dc" | grep -oE 'ghcr\.io/mikeyb20/bms-bridge-evals:[^[:space:]]+' | sed 's/.*://')
check "$dc" "evals build ref or image tag" "${ctx[@]}" "${img[@]}"

[ "$fail" -eq 0 ] && echo "ok: every evals pin is $pin"
exit "$fail"
