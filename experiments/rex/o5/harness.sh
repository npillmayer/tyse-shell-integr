# Shared O5 integration setup. Source only from check.sh or check-lua.sh.
. ./rex.sh
scratch=$(mktemp -d /tmp/tyse-o5.XXXXXXXX)
echo "O5 logs in $scratch"
go build -o "$scratch/statusdemo" ./statusdemo
rex version | tee "$scratch/version"
mkdir "$scratch/home"
export HOME="$scratch/home"
unset REX_SERVER REX_CONFIG REX_CLIENT REX_BLOCK REX_SESSION ENV BASH_ENV
export O5_SERVER="unix://$scratch/server.sock"
: > "$scratch/init.lua"
server=
observers=
stream=
stop_stream() {
    if [ -n "$stream" ]; then
        kill "$stream" 2>/dev/null || true
        wait "$stream" 2>/dev/null || true
        stream=
    fi
}
stop_observer() {
    if [ -s "$scratch/$1.pid" ]; then
        pid=$(cat "$scratch/$1.pid")
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
        : > "$scratch/$1.pid"
    fi
}
cleanup() {
    for observer in $observers; do stop_observer "$observer"; done
    stop_stream
    if [ -n "$server" ]; then
        kill "$server" 2>/dev/null || true
        wait "$server" 2>/dev/null || true
    fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP
rex server run --config "$scratch/init.lua" --state-dir "$scratch" --listen "$O5_SERVER" \
    --restore=false --no-fs --log-level error >"$scratch/server.log" 2>&1 &
server=$!
log=$scratch
fail() {
    echo "FAIL $log  $*" >&2
    for f in "$log/screen" "$log/events.err" "$scratch/server.log"; do
        if [ -s "$f" ]; then tail -10 "$f" >&2; fi
    done
    exit 1
}
tries=0
until [ -S "$scratch/server.sock" ]; do
    tries=$((tries+1))
    [ "$tries" -lt 100 ] && kill -0 "$server" 2>/dev/null || fail "server startup"
    sleep 0.05
done

# A visible marker follows each OSC write on the same PTY. It proves the
# emulator has consumed that output before we query the separate status API.
wait_screen() {
    tries=0
    while :; do
        rx capture -s "$session" -b "$block" --trim --unwrap > "$log/screen"
        last=$(awk 'NF { line=$0 } END { print line }' "$log/screen")
        case "$last" in "$1"*) return ;; esac
        tries=$((tries+1))
        [ "$tries" -lt 100 ] || fail "waiting for '$1'"
        sleep 0.04
    done
}

new_shell() {
    log=$scratch
    # Give a private interactive /bin/sh a known prompt with OSC 133 A.
    # This makes prompt lifetime reproducible without the user's dotfiles.
    prompt=$(printf '\033]133;A\007O5> ')
    rx new "O5-$1" -c "$scratch" --shell=none --env "PS1=$prompt" --json -- /bin/sh -i > "$scratch/$1.json"
    session=$(jq -er .session_id "$scratch/$1.json")
    block=$(jq -er '.initial_windows[0].block_ids[0]' "$scratch/$1.json")
    rx block inspect -s "$session" "$block" --json > "$scratch/$1.inspect.json"
    jq -e '.api.methods.program_status != null' "$scratch/$1.inspect.json" >/dev/null ||
        fail "terminal does not advertise program_status"
    wait_screen "O5>"
}

subscribe() {
    : > "$log/events.jsonl"
    rex --autostart=false -S "$O5_SERVER" events -s "$session" --json \
        >"$log/events.jsonl" 2>"$log/events.err" &
    stream=$!
    tries=0
    # Inspections create harmless control-client events. Require an actual
    # session event before starting the demo so subscription startup can't race it.
    until grep -q '"session_event"' "$log/events.jsonl"; do
        tries=$((tries+1))
        [ "$tries" -lt 50 ] && kill -0 "$stream" 2>/dev/null || fail "event subscription"
        rx session inspect "$session" --json >/dev/null
        sleep 0.04
    done
}

snapshot() {
    if [ "$1" = B6 ]; then
        sh ./watch.sh "$session" "$block" --json > "$log/$1.json"
    else
        rx block call -s "$session" -b "$block" program_status > "$log/$1.json"
    fi
    jq -e --arg mode "$mode" --arg step "$1" --arg outcome "$outcome" --arg scenario "$scenario" \
        -f expect.jq "$log/$1.json" >/dev/null || fail "$1 snapshot (see $log/$1.json)"
}

begin_run() {
    mode=$1
    outcome=$2
    scenario=${3:-publication}
    name=$mode-$outcome-$scenario
    log="$scratch/$name"
    mkdir "$log"
    subscribe
    wait_screen "O5>"
    rx send -s "$session" -b "$block" "./statusdemo --mode=$mode --outcome=$outcome --scenario=$scenario --gate=$name; echo O5-exit=\$?"
    rx send-key -s "$session" -b "$block" enter

    steps='A0 A1 A2 A3 A4 B2 A5 B3 B4 B5 A6 A7 B6 A8 A9 B7 A10'
    if [ "$scenario" = siblings ]; then steps='A0 A1 S1 S2 S3 S4 S5 A10'; fi
}

end_run() {
    wait_screen "O5>"
    case "$outcome" in success) rc=0 ;; failed) rc=1 ;; cancelled) rc=130 ;; timeout) rc=124 ;; esac
    [ "$(awk '/^O5-exit=/ {e=$0} END {print e}' "$log/screen")" = "O5-exit=$rc" ] || fail "expected exit $rc"
    snapshot A11
    kill -0 "$stream" 2>/dev/null || fail "event stream disconnected"
    stop_stream
    jq -c --arg session "$session" --arg block "$block" -f events.jq "$log/events.jsonl" > "$log/status.jsonl"
    jq -es --arg mode "$mode" --arg outcome "$outcome" --arg scenario "$scenario" \
        --slurpfile before "$log/A0.json" --slurpfile after "$log/A11.json" \
        -f verify-events.jq "$log/status.jsonl" >/dev/null || fail "status events (see $log/status.jsonl)"
}
