#!/usr/bin/env bash
set -euo pipefail

if [[ "$(./receipt-cli --version)" != v0.4.0 ]]; then
    printf '%s\n' 'This example requires Counts Matrix Receipt v0.4.0.' >&2
    exit 2
fi

format_args=(--format json)
case "${1-detailed}" in
    detailed) ;;
    counts-only) format_args+=(--counts-only) ;;
    *) printf '%s\n' 'Receipt mode must be detailed or counts-only.' >&2; exit 2 ;;
esac

mkdir -p scratch
temporary_receipt=$(mktemp 'receipt.XXXXXXXX')
trap 'rm -f -- "$temporary_receipt"' EXIT

status=0
./receipt-cli compare \
    --baseline baseline-bundle/bundle.json \
    --candidate candidate-bundle/bundle.json \
    "${format_args[@]}" --scratch-dir scratch > "$temporary_receipt" || status=$?

case "$status" in
    0|1) ;;
    *) exit "$status" ;;
esac
if [[ ! -s "$temporary_receipt" ]]; then
    printf '%s\n' 'Counts Matrix Receipt returned no JSON.' >&2
    exit 2
fi

mv -- "$temporary_receipt" receipt.json
printf '%s\n' "$status" > receipt.status
