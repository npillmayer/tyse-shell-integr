#!/bin/sh
# O5.C. Compare long-lived Lua observers with the independent O5.A/B checks.
set -eu
cd "$(dirname "$0")"
usage() { echo "Usage: sh check-lua.sh [all|flat|tree]" >&2; exit 2; }
[ "$#" -le 1 ] || usage
case "${1:-all}" in all|flat|tree) only=${1:-all} ;; *) usage ;; esac
. ./harness.sh

# Each listener has a unique log and its own control connection. Keep the
# CLI PID directly so that stopping one listener never affects the others.
listen() {
    label=$1
    shift
    observers="$observers $label"
    : > "$scratch/$label.jsonl"
    rex --autostart=false -S "$O5_SERVER" do -s "$session" ./observe.lua \
        "target=$block" probe=true --fail-fast --for 3m "$@" \
        >"$scratch/$label.jsonl" 2>"$scratch/$label.err" &
    echo $! > "$scratch/$label.pid"
    sync_observer "$label"
}

# A new client_connected callback is a barrier in the Lua event loop.
# Trigger it after the checkpoint, then inspect the observer's own table.
sync_observer() {
    file="$scratch/$1.jsonl"
    before=$(wc -l < "$file")
    attempts=0
    while :; do
        attempts=$((attempts+1))
        if ! kill -0 "$(cat "$scratch/$1.pid")" 2>/dev/null || [ "$attempts" -gt 40 ]; then
            cat "$scratch/$1.err" >&2
            fail "no event callback from $1"
        fi
        rx session inspect "$session" --json >/dev/null
        sleep 0.02
        if tail -n "+$((before+1))" "$file" | jq -Rn -e 'any(inputs | fromjson?; .kind == "probe" and .client_id != null)' >/dev/null; then
            break
        fi
    done
}

# Snapshot IDs are absent for the default record. Lua uses the empty string.
compare_state() {
    jq -es --slurpfile expected "$2" --arg kind "${3:-probe}" '
        def fields: {app, title, state, msg, progress};
        (reduce $expected[0].records[] as $r ({}; .[$r.id // ""] = ($r | fields))) as $want |
        [ .[] | select(.kind == $kind) ][-1] as $last |
        ($last.records | to_entries | map({key, value:(.value | fields)}) | from_entries) as $got |
        if $last == null or $want != $got then error("expected \($want), got \($got)") else true end
    ' "$scratch/$1.jsonl" >/dev/null || fail "Lua $1 differs from $2"
}

check_log() {
    jq -es "$2" "$1" >/dev/null || fail "$3 ($1)"
}

# This second terminal uses exactly the same application and default ID.
# It takes focus while the observed demo is held before its first report.
other_terminal() {
    other=$(rx window new -s "$session" -c "$scratch" --shell=none --keep-open --json \
        -- "$scratch/statusdemo" --mode=flat --delay=0 | jq -er '.block_ids[0]')
    rx wait "$other" --for 5s --json >/dev/null
    rx block call -s "$session" -b "$other" program_status |
        jq -e 'any(.records[]; .app == "tyse-hugo" and .state == "done")' >/dev/null ||
        fail "missing status from other block"
    # A fresh observer must query the explicit target even with a second
    # terminal available. The completed run belongs to the other block.
    listen focused -b "$other" mode=both
    compare_state focused "$log/A0.json" snapshot
    stop_observer focused
}

tree_checkpoint() {
    case "$step" in
        B4)
            listen late root=book mode=both
            compare_state late "$log/B4.json" snapshot
            check_log "$scratch/late.jsonl" 'all(.[]; .kind != "reaction")' "replayed old errors"
            check_log "$scratch/late.jsonl" 'any(.[]; .kind=="snapshot" and .active_children==3 and .failed_children==1)' "wrong B4 summary"
            # Keep two non-matching listeners through recovery. A substring
            # match on the branch or a missing app check would leak records.
            listen wrong-root root=boo mode=both
            listen wrong-app root=book app=other mode=both
            ;;
        B5)
            sync_observer late
            compare_state late "$log/B5.json"
            check_log "$scratch/late.jsonl" 'any(.[]; .reaction=="operation_retired" and .id=="book/2/1/1")' "missing recovery"
            stop_observer late
            for negative in wrong-root wrong-app; do
                sync_observer "$negative"
                stop_observer "$negative"
                check_log "$scratch/$negative.jsonl" '
                    all(.[]; (.kind=="probe" or .kind=="snapshot") and .records=={})' "leaked status to $negative"
            done
            ;;
        B6)
            listen restarted root=book mode=both
            compare_state restarted "$log/B6.json" snapshot
            ;;
        A10)
            sync_observer restarted
            compare_state restarted "$log/A10.json"
            check_log "$scratch/restarted.jsonl" '
                [.[] | select(.reaction=="build_started" or .reaction=="build_completed") | .reaction]
                == ["build_completed"]' "lost completion after restart"
            stop_observer restarted
            listen finished root=book mode=both
            compare_state finished "$log/A10.json" snapshot
            check_log "$scratch/finished.jsonl" 'all(.[]; .kind != "reaction")' "replayed completion"
            stop_observer finished
            ;;
    esac
}

observe_run() {
    from=$(wc -l < "$scratch/$primary.jsonl")
    begin_run "$@"
    for step in $steps; do
        wait_screen "O5 $step "
        snapshot "$step"
        if [ "$mode/$step" = off/A0 ]; then other_terminal; fi
        sync_observer "$primary"
        compare_state "$primary" "$log/$step.json"
        if [ "$name" = tree-success-publication ]; then tree_checkpoint; fi
        : > "$log/$step.release"
    done
    end_run
    sync_observer "$primary"
    compare_state "$primary" "$log/A11.json"
    tail -n "+$((from+1))" "$scratch/$primary.jsonl" | jq -c 'select(.kind != "probe")' > "$log/lua.jsonl"
    jq -es --slurpfile cli "$log/status.jsonl" --arg block "$block" --arg session "$session" \
        --arg mode "$mode" --arg outcome "$outcome" --arg scenario "$scenario" \
        -f verify-lua.jq "$log/lua.jsonl" >/dev/null || fail "Lua trace or reactions for $name"
    echo "PASS $name  Lua records, CLI trace and reactions"
}

if [ "$only" != tree ]; then
    new_shell lua-flat
    primary=flat
    listen flat mode=both
    observe_run off success
    observe_run flat success
    observe_run flat failed
    observe_run flat cancelled
    observe_run flat timeout
    stop_observer flat
fi
if [ "$only" != flat ]; then
    new_shell lua-tree
    primary=tree
    listen tree mode=both root=book
    listen twin mode=trace root=book
    observe_run tree success
    sync_observer twin
    compare_state twin "$log/A11.json"
    stop_observer twin
    jq -es --slurpfile first "$log/lua.jsonl" '
        all(.[]; .kind != "reaction") and
        ([.[] | select(.kind=="trace")] == [$first[] | select(.kind=="trace")])
    ' "$scratch/twin.jsonl" >/dev/null || fail "independent observer trace"
    observe_run tree failed
    listen reactions root=book
    observe_run tree success siblings
    sync_observer reactions
    stop_observer reactions
    jq -es --slurpfile first "$log/lua.jsonl" '
        [.[] | select(.kind!="probe")] == [$first[] | select(.kind=="reaction")]
    ' "$scratch/reactions.jsonl" >/dev/null || fail "reactions-only observer"
    stop_observer tree
fi
