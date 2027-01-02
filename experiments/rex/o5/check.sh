#!/bin/sh
# Drive a private interactive shell. Never send input to an existing session.
set -eu
cd "$(dirname "$0")"
usage() { echo "Usage: sh check.sh [all|flat|tree]" >&2; exit 2; }
[ "$#" -le 1 ] || usage
case "${1:-all}" in all|flat|tree) only=${1:-all} ;; *) usage ;; esac
. ./harness.sh

run() {
    begin_run "$@"
    for step in $steps; do
        wait_screen "O5 $step "
        snapshot "$step"
        if [ "$step" = B6 ]; then
            sh ./watch.sh "$session" "$block" --once > "$log/watch.txt"
            if [ "$mode" = tree ]; then
                grep -q '^book/2 .*42% .*Typesetting .*Painting pages' "$log/watch.txt" ||
                    fail "inspector missed the active renderer"
            fi
        fi
        : > "$log/$step.release"
    done
    end_run
    echo "PASS $name  snapshots, prompt, exit $rc and events"
}

if [ "$only" != tree ]; then
    new_shell flat
    run off success
    run flat success
    run flat failed
    run flat cancelled
    run flat timeout
fi
if [ "$only" != flat ]; then
    new_shell tree
    run tree success
    run tree failed
    run tree success siblings
fi
