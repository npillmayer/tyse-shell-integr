#!/bin/sh
# Inspect a specified terminal from a different tab or an external shell.
set -eu
cd "$(dirname "$0")"
usage() { echo "Usage: sh watch.sh SESSION_ID BLOCK_ID [--once|--events|--json]" >&2; exit 2; }
[ "$#" -ge 2 ] && [ "$#" -le 3 ] || usage
session=$1
block=$2
case "$session/$block" in session:?*/block:?*) ;; *) usage ;; esac
mode=${3:-watch}
case "$mode" in watch|--once|--events|--json) ;; *) usage ;; esac
. ./rex.sh
rx block inspect -s "$session" "$block" --json |
    jq -e --arg b "$block" --arg s "$session" '
        .session_id == $s and .block.block_id == $b and .api.methods.program_status != null' >/dev/null ||
    { echo "Cannot inspect program_status on $block" >&2; exit 1; }

if [ "$mode" = --events ]; then
    rx events -s "$session" --json |
        jq --unbuffered -c --arg session "$session" --arg block "$block" -f events.jq
    exit
fi
while :; do
    snapshot=$(rx block call -s "$session" -b "$block" program_status)
    if [ "$mode" = --json ]; then
        printf '%s\n' "$snapshot"
        break
    fi
    if [ "$mode" = watch ] && [ -t 1 ]; then printf '\033[H\033[2J'; fi
    printf '%s  %s  %s\n' "$(date +%T)" "$session" "$block"
    printf '%s\n' "$snapshot" | jq -r '
        def pad($width): . + (" " * ([$width - length, 1] | max));
        if .records == [] then "(no status records)"
        else
            ["ID","STATE","PROGRESS","APP","TITLE","MESSAGE"],
            (.records | sort_by(.id // "") | .[] |
                [(.id // "(default)"), .state, (if .progress != null then "\(.progress)%" else "-" end),
                 (.effective_app // .app // "-"), (.title // "-"), (.msg // "-")])
            | (.[0] | pad(15)) + (.[1] | pad(10)) + (.[2] | pad(10)) +
              (.[3] | pad(14)) + (.[4] | pad(22)) + .[5]
        end'
    [ "$mode" = watch ] || break
    sleep 1
done
