#!/bin/sh
# R3. Run the workflow and real Rex CLI with the R1 Go fixture.
set -eu
cd "$(dirname "$0")"
usage() { echo "Usage: sh check.sh [all|sequential|supervised|R3.1 ... R3.17]" >&2; exit 2; }
test "$#" -le 1 || usage
case ${1:-all} in
    all|sequential|supervised|R3.[1-9]|R3.1[0-7]) ;;
    *) usage ;;
esac
only=${1:-all}
command -v rex >/dev/null || { echo "Add the Rex CLI to PATH first" >&2; exit 1; }
command -v jq >/dev/null || { echo "Install jq first" >&2; exit 1; }

scratch=$(mktemp -d /tmp/tyse-r3.XXXXXXXX)
echo "R3 logs in $scratch"
go build -o "$scratch/fontfind" ../r1
"$scratch/fontfind" -json -prefer face-2 |
    jq -es '. == [{"selected":"face-2"}]' >/dev/null
test "$("$scratch/fontfind" -prefer face-2)" = "face-2  Example Serif (Project)"

# Record actual process starts. Inject faults only in these temporary wrappers.
cat > "$scratch/adapter" <<'SH'
#!/bin/sh
set -eu
echo "$1" >> "$R3_LOG/trace"
case "$R3_CASE/$1" in
    R3.3/prepare) echo "cannot prepare book" >&2; exit 23 ;;
    R3.4/prepare) printf '{"project":'; exit 0 ;;
    R3.6/prepare) echo "reading book preferences" >&2 ;;
    R3.7/prepare) echo "$$" > "$R3_LOG/pid"; exec sleep 15 ;;
    */finish)
        cat > "$R3_LOG/decision.json"
        exec ./hugo-adapter.sh "$@" < "$R3_LOG/decision.json" ;;
esac
exec ./hugo-adapter.sh "$@"
SH
cat > "$scratch/find" <<'SH'
#!/bin/sh
set -eu
echo fontfind >> "$R3_LOG/trace"
printf '%s\n' "$@" > "$R3_LOG/argv"
echo "$$" > "$R3_LOG/pid"
case "$R3_CASE" in
    R3.8|R3.9|R3.17)
        # Hold the child until the test has observed the required state.
        until test -f "$R3_LOG/release"; do sleep 0.02; done ;;
    R3.15) echo "cannot load fonts" >&2; exit 29 ;;
    R3.16) exec sleep 15 ;;
esac
exec "$(dirname "$0")/fontfind" "$@"
SH
chmod +x "$scratch/adapter" "$scratch/find"

# Use a private server with no sessions or configuration from the user's home.
export HOME="$scratch"
unset REX_SERVER REX_CONFIG REX_CLIENT REX_BLOCK REX_SESSION
address="unix://$scratch/server.sock"
: > "$scratch/init.lua"
rex server run --config "$scratch/init.lua" --state-dir "$scratch" \
    --listen "$address" --exit-empty --restore=false --no-fs --log-level error \
    > "$scratch/server.log" 2>&1 &
server=$!
attempts=0
until test -S "$scratch/server.sock"; do
    attempts=$((attempts + 1))
    if ! kill -0 "$server" 2>/dev/null || [ "$attempts" -ge 100 ]; then
        cat "$scratch/server.log" >&2
        exit 1
    fi
    sleep 0.05
done

fail() {
    echo "FAIL $R3_CASE  $*" >&2
    cat "$R3_LOG/stderr" >&2
    exit 1
}

new_log() {
    export R3_LOG="$scratch/$1"
    mkdir -p "$R3_LOG"
    : > "$R3_LOG/trace"
}

verify() {
    stages=$1
    expected=$2
    actual=$(paste -sd ' ' "$R3_LOG/trace")
    test "$actual" = "$stages" || fail "stages '$actual', expected '$stages'"
    if [ "$stages" = "prepare fontfind finish" ]; then
        test "$status" -eq 0 || fail "unexpected exit $status"
        jq -es --arg id "$expected" \
            '. == [{project:"book", font:{key:"font.body", selected:$id}}]' \
            "$R3_LOG/decision.json" >/dev/null || fail "incorrect finish input"
        jq -es --arg id "$expected" \
            '. == [{outcome:"prepared", project:"book", body_font:$id}]' \
            "$R3_LOG/stdout" >/dev/null || fail "incorrect publication JSON"
    else
        test "$status" -ne 0 || fail "unexpected success"
        test ! -s "$R3_LOG/stdout" || fail "unexpected stdout on failure"
        grep -Fq "$expected" "$R3_LOG/stderr" || fail "missing diagnostic '$expected'"
    fi
}

check() {
    case "$only" in all|sequential|"$1") ;; *) return 0 ;; esac
    export R3_CASE="$1"
    new_log "$R3_CASE"
    stages=$2
    expected=$3
    shift 3
    status=0
    rex --autostart=false -S "$address" do ./workflow.lua --json \
        "adapter=$scratch/adapter" "fontfind=$scratch/find" "$@" \
        > "$R3_LOG/stdout" 2> "$R3_LOG/stderr" || status=$?
    verify "$stages" "$expected"
    case "$R3_CASE" in
        R3.3) grep -Fq "cannot prepare book" "$R3_LOG/stderr" || fail "lost error" ;;
        R3.6) grep -Fq "reading book preferences" "$R3_LOG/stderr" || fail "lost stderr" ;;
        R3.7)
            test -s "$R3_LOG/pid" || fail "missing child PID"
            if kill -0 "$(cat "$R3_LOG/pid")" 2>/dev/null; then fail "child still running"; fi
            ;;
    esac
    echo "PASS $R3_CASE  $stages ($expected)"
}

check R3.1 "prepare fontfind finish" face-2
check R3.2 "prepare fontfind finish" face-1 prefer=face-1
check R3.3 "prepare" "prepare exited with status 23"
check R3.4 "prepare" "prepare returned invalid JSON"
check R3.5 "prepare fontfind" "fontfind exited with status 1" prefer=face-99
check R3.6 "prepare fontfind finish" face-2
check R3.7 "prepare" "prepare timed out" timeout=1

# R3.B. Keep the PID of the actual Rex process for inspection and SIGINT.
launch() {
    new_log "$1"
    shift
    rex --autostart=false -S "$address" do ./workflow.lua --all --fail-fast --for 12s \
        mode=supervised trace=true "server=$address" \
        "adapter=$scratch/adapter" "fontfind=$scratch/find" "$@" \
        > "$R3_LOG/stdout" 2> "$R3_LOG/stderr" &
    workflow=$!
}

live_child() {
    attempts=0
    until test -s "$R3_LOG/pid" && grep -q "^${1:-started} " "$R3_LOG/stderr"; do
        attempts=$((attempts + 1))
        if [ "$attempts" -ge 100 ] || ! kill -0 "$workflow" 2>/dev/null; then
            fail "missing live child or ${1:-started} trace"
        fi
        sleep 0.02
    done
    kill -0 "$(cat "$R3_LOG/pid")" 2>/dev/null || fail "child already gone"
}

collect() {
    status=0
    wait "$workflow" || status=$?
    verify "$1" "$2"
    id=$(awk '/^registered / {print $2}' "$R3_LOG/stderr")
    case "$id" in client:*) ;; *) fail "missing client ID" ;; esac
    # Check every argument. Only the local-choice control may pass -prefer.
    shift 2
    printf '%s\n' -server "$address" -client "$id" -json "$@" |
        cmp -s - "$R3_LOG/argv" || fail "unexpected fontfind arguments"
    if kill -0 "$(cat "$R3_LOG/pid")" 2>/dev/null; then fail "child still running"; fi
}

# Require a single round trip, in order, while the actual child is alive.
exchange() {
    awk -v outcome="$1" -v pid="$(cat "$R3_LOG/pid")" -v selected="$expected" '
        /^started /   { if (step != 0 || $2 != pid) bad=1; step=1 }
        /^request /   { if (step != 1 || $2 != "tyse.font.select" || $4 != "running") bad=1
                        call=$3; step=2 }
        /^replied /   { if (step != 2 || $2 != outcome || $3 != call) bad=1
                        if (outcome == "answered" && $4 != selected) bad=1
                        step=3 }
        /^completed / { if (step != 3 || $2 != pid) bad=1; step=4 }
        END { exit (bad || step != 4) }
    ' "$R3_LOG/stderr" || fail "expected one $1 exchange with the running child"
}

supervised() {
    case "$only" in all|supervised|"$1") ;; *) return 0 ;; esac
    export R3_CASE="$1"
    shift
    launch "$R3_CASE" "$@"
    case "$R3_CASE" in
        R3.8)
            live_child
            id=$(sed -n '4p' "$R3_LOG/argv")
            rex --autostart=false -S "$address" client inspect "$id" --json > "$R3_LOG/inspect.json"
            jq -e --arg id "$id" --argjson pid "$workflow" '
                .client.client_id == $id and .client.principal.pid == $pid and
                (.client.info.label | startswith("tyse-r3-")) and
                any(.actions[]; .name == "tyse.font.select" and .kind == "client")
            ' "$R3_LOG/inspect.json" >/dev/null || fail "child did not target its own parent"
            touch "$R3_LOG/release" ;;
        R3.9)
            # The timer must fire while the child is blocked before its request.
            live_child waiting
            touch "$R3_LOG/release" ;;
        R3.16)
            live_child
            kill -INT "$workflow" ;;
    esac
    case "$R3_CASE" in
        R3.13)
            collect "prepare fontfind" "fontfind exited with status 1"
            grep -Fq 'input required for "font.body"' "$R3_LOG/stderr" || fail "lost policy miss"
            exchange unhandled ;;
        R3.14)
            collect "prepare fontfind finish" face-3 -prefer face-3
            if grep -Eq '^(request|replied) ' "$R3_LOG/stderr"; then fail "unexpected request"; fi ;;
        R3.15)
            collect "prepare fontfind" "fontfind exited with status 29"
            grep -Fq "cannot load fonts" "$R3_LOG/stderr" || fail "lost child diagnostic" ;;
        R3.16)
            collect "prepare fontfind" "interrupted"
            test "$status" -eq 130 || fail "expected interrupt status 130" ;;
        R3.12) collect "prepare fontfind finish" face-1; exchange answered ;;
        *) collect "prepare fontfind finish" face-2; exchange answered ;;
    esac
    echo "PASS $R3_CASE  $stages ($expected)"
}

supervised R3.8
supervised R3.9
supervised R3.10
supervised R3.11
supervised R3.12 prefer=face-1
supervised R3.13 prefer=face-99
supervised R3.14 local_prefer=face-3
supervised R3.15
supervised R3.16

case "$only" in
    all|supervised|R3.17)
        export R3_CASE=R3.17
        launch R3.17/project prefer=face-2
        live_child
        project_pid=$workflow
        launch R3.17/system prefer=face-1
        live_child
        kill -0 "$project_pid" 2>/dev/null || fail "workflows did not overlap"
        touch "$scratch/R3.17/project/release" "$scratch/R3.17/system/release"
        collect "prepare fontfind finish" face-1
        exchange answered
        system_id=$id
        R3_LOG="$scratch/R3.17/project"
        workflow=$project_pid
        collect "prepare fontfind finish" face-2
        exchange answered
        test "$id" != "$system_id" || fail "workflows shared a client"
        echo "PASS R3.17  two concurrent supervisors (face-2 and face-1)" ;;
esac
wait "$server"
