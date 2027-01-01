# Shared by check.sh and check-go.sh. Source from experiments/rex/r2.
command -v rex >/dev/null || { echo "Add the Rex CLI to PATH first" >&2; exit 1; }
command -v jq >/dev/null || { echo "Install jq first" >&2; exit 1; }

scratch=$(mktemp -d /tmp/tyse-r2.XXXXXXXX)
echo "R2 logs in $scratch"

# Build any Go executable before changing HOME. Each test supplies init.lua.
start_r2_server() {
    export HOME="$scratch"
    unset REX_SERVER REX_CONFIG REX_CLIENT REX_BLOCK REX_SESSION
    address="unix://$scratch/server.sock"
    rex server run --config "$scratch/init.lua" --state-dir "$scratch" \
        --listen "$address" --exit-empty --restore=false --no-fs --log-level error \
        > "$scratch/server.log" 2>&1 &
    server=$!
    wait_for test -S "$scratch/server.sock"
}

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
