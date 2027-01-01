#!/bin/sh
# R2. Use only a temporary Rex server, with no sessions or graphical client.
set -eu
cd "$(dirname "$0")"
suite=${1:-all}
case "$suite" in
    all|echo|font) ;;
    *) echo "Usage: sh check.sh [all|echo|font]" >&2; exit 2 ;;
esac
command -v rex >/dev/null || { echo "Add the Rex CLI to PATH first" >&2; exit 1; }
command -v jq >/dev/null || { echo "Install jq first" >&2; exit 1; }

scratch=$(mktemp -d /tmp/tyse-r2.XXXXXXXX)
echo "R2 logs in $scratch"
export HOME="$scratch"
unset REX_SERVER REX_CONFIG REX_CLIENT REX_BLOCK REX_SESSION
address="unix://$scratch/server.sock"
: > "$scratch/init.lua"
rex server run --config "$scratch/init.lua" --state-dir "$scratch" \
    --listen "$address" --exit-empty --restore=false --no-fs --log-level error \
    > "$scratch/server.log" 2>&1 &
server=$!

r2_rex() {
    rex --autostart=false -S "$address" "$@"
}

# Bound startup and log checks. The receivers stop on their own via --for.
wait_for() {
    attempts=0
    until "$@"; do
        attempts=$((attempts + 1))
        if [ "$attempts" -ge 100 ]; then
            echo "Timed out waiting for $*" >&2
            exit 1
        fi
        sleep 0.05
    done
}

client_id() {
    r2_rex client ls --all --json | jq -er --arg label "$1" '
        [.clients[] | select(.info.label == $label and .connection_state == "connected") | .client_id]
        | if length == 1 then .[0] else error("expected one " + $label) end'
}

send_echo() {
    jq -cn --arg id "$1" --arg message "$2" \
        '{client_id:$id, action:"tyse.echo", args:{message:$message}, timeout_ms:3000}' |
        r2_rex api call client.perform -
}

check_echo() {
    response=$(send_echo "$1" "$2") || return 1
    printf '%s\n' "$response"
    printf '%s\n' "$response" | jq -e --arg id "$1" --arg message "$2" --argjson count "$3" '
        .performed_by == $id and .result == {message:$message, count:$count}' >/dev/null
}

check_echo_receivers() {
    r2_rex do ./receiver.lua --all --for 10s --fail-fast > "$scratch/a.log" 2>&1 &
    pid_a=$!
    wait_for grep -qs '^listening as tyse-r2$' "$scratch/a.log"
    echo "PASS R2.1  Receiver A started"

    a=$(client_id tyse-r2)
    r2_rex client inspect "$a" --json | jq -e --arg id "$a" \
        '.client.client_id == $id and ((.actions // []) | length == 0)' >/dev/null
    echo "PASS R2.2  Found $a without advertised actions"

    wait_for grep -q '^joined client:' "$scratch/a.log"
    echo "PASS R2.3  A received client_joined"

    message='Hello from fontfind'
    # Check delivery separately even if the reply failed or timed out.
    reply_status=0
    check_echo "$a" "$message" 1 || reply_status=$?
    wait_for grep -q '^request ' "$scratch/a.log"
    call_id=$(sed -n 's/^request //p' "$scratch/a.log" | jq -er --arg message "$message" '
        select(.type == "client_perform_requested" and .action == "tyse.echo" and .args.message == $message)
        | .call_id | select(type == "string" and length > 0)')
    echo "PASS R2.4  Directed request arrived with call ID $call_id"

    test "$reply_status" -eq 0
    wait_for grep -q '^replied ' "$scratch/a.log"
    sed -n 's/^replied //p' "$scratch/a.log" | jq -e --arg id "$call_id" \
        '.call_id == $id and .result.count == 1' >/dev/null
    echo "PASS R2.5  The reply reached the sender"

    check_echo "$a" 'A second message' 2
    echo "PASS R2.6  A retained its count"

    r2_rex do ./receiver.lua label=tyse-r2-b --all --for 16s --fail-fast > "$scratch/b.log" 2>&1 &
    pid_b=$!
    wait_for grep -qs '^listening as tyse-r2-b$' "$scratch/b.log"
    b=$(client_id tyse-r2-b)
    test "$a" != "$b"
    check_echo "$b" 'Only for B' 1
    check_echo "$a" 'Back to A' 3
    echo "PASS R2.7  A and B have independent counters"

    # Keep B alive so a disconnected server cannot masquerade as a stale ID.
    wait "$pid_a"
    if send_echo "$a" 'Too late' > "$scratch/stale.log" 2>&1; then
        echo "Unexpected success for disconnected receiver A" >&2
        exit 1
    fi
    cat "$scratch/stale.log"
    grep -q 'code=not_found' "$scratch/stale.log"
    grep -Fq "$a" "$scratch/stale.log"
    check_echo "$b" 'B is still here' 2
    echo "PASS R2.8  The old ID returned not_found while B still replied"
}

# Read just the R1 selection from stdin. The preference belongs to the receiver.
send_font() {
    jq -c --arg id "$1" \
        '{client_id:$id, action:"tyse.font.select", args:., timeout_ms:3000}' |
        r2_rex api call client.perform -
}

check_font() {
    response=$(send_font "$1")
    printf '%s\n' "$response"
    printf '%s\n' "$response" | jq -e --arg id "$1" --arg want "$2" '
        .performed_by == $id and .result == (
            if $want == "unhandled" then {outcome:"unhandled"}
            else {outcome:"answered", answer:{selected:$want}} end
        )' >/dev/null
}

check_font_receivers() {
    fixture=../r1/candidates.json
    r2_rex do ./receiver.lua label=tyse-project prefer=face-2 --all --for 10s --fail-fast \
        > "$scratch/project.log" 2>&1 &
    pid_project=$!
    wait_for grep -qs '^listening as tyse-project$' "$scratch/project.log"
    project=$(client_id tyse-project)
    r2_rex client inspect "$project" --json > "$scratch/inspect.json"
    jq -e --arg id "$project" '
        .client.client_id == $id and (.actions | length == 1) and
        (.actions[0] | .kind == "client" and .name == "tyse.font.select" and
            .args.properties.options.type == "array")' "$scratch/inspect.json" >/dev/null
    # The advertised schema should also be enforced on calls.
    if jq 'del(.options)' "$fixture" | send_font "$project" > "$scratch/invalid.log" 2>&1; then
        echo "Unexpected success for a selection without options" >&2
        exit 1
    fi
    grep -q 'code=bad_request' "$scratch/invalid.log"
    echo "PASS R2.9  $project advertises tyse.font.select and Rex enforces its schema"

    if send_echo "$project" 'Unadvertised' > "$scratch/unadvertised.log" 2>&1; then
        echo "Unexpected success for tyse.echo on a font receiver" >&2
        exit 1
    fi
    grep -q 'code=not_supported' "$scratch/unadvertised.log"
    if grep -q '^request ' "$scratch/project.log"; then
        echo "An invalid or unadvertised request reached Lua" >&2
        exit 1
    fi
    echo "PASS R2.10  Rex rejected tyse.echo before delivery"

    check_font "$project" face-2 < "$fixture"
    # The higher-level CLI returns the result directly, as in R1.
    r2_rex -C "$project" do tyse.font.select --args - --json < "$fixture" |
        jq -e '. == {outcome:"answered", answer:{selected:"face-2"}}' >/dev/null
    echo "PASS R2.11  Project preference selected face-2"

    jq '.options |= reverse' "$fixture" | check_font "$project" face-2
    echo "PASS R2.12  Reversing the options preserved the ID"

    r2_rex do ./receiver.lua label=tyse-system prefer=face-1 --all --for 8s --fail-fast \
        > "$scratch/system.log" 2>&1 &
    pid_system=$!
    wait_for grep -qs '^listening as tyse-system$' "$scratch/system.log"
    system=$(client_id tyse-system)
    test "$project" != "$system"
    check_font "$project" face-2 < "$fixture"
    check_font "$system" face-1 < "$fixture"
    echo "PASS R2.13  Same question, two receivers, different IDs"

    jq '.options |= map(select(.id != "face-2"))' "$fixture" | check_font "$project" unhandled
    # A decision outside this project's scope also passes on. Ambiguous IDs
    # are an invalid question and must never turn into a policy decision.
    jq '.subject = "another-book"' "$fixture" | check_font "$project" unhandled
    if jq '.options[0].id = .options[1].id' "$fixture" | send_font "$project" > "$scratch/duplicate.log" 2>&1; then
        echo "Unexpected success for duplicate font IDs" >&2
        exit 1
    fi
    grep -q 'code=refused' "$scratch/duplicate.log"
    grep -q 'duplicate font ID' "$scratch/duplicate.log"
    echo "PASS R2.14  Missing preference returned unhandled without an answer"

    wait "$pid_project"
    wait "$pid_system"
}

wait_for test -S "$scratch/server.sock"
if [ "$suite" != font ]; then check_echo_receivers; fi
if [ "$suite" != echo ]; then check_font_receivers; fi
# B stays connected across the transition to R2.B, keeping the server alive.
if [ "$suite" != font ]; then wait "$pid_b"; fi
wait "$server"
