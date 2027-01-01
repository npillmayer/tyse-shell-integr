#!/bin/sh
# R2.C. Run the offline tests, then use the real Go caller, Rex CLI and Lua
# receivers. Only the human choice in the server's R1.A action is simulated.
set -eu
cd "$(dirname "$0")"
. ./test-server.sh

go test -count=1 ../r1
go build -o "$scratch/fontfind" ../r1

# Give the native action a deterministic answer on this server only.
ln -s "$PWD/../r1/pick_font.lua" "$scratch/r1_picker.lua"
: > "$scratch/picker.log"
cat > "$scratch/init.lua" <<'LUA'
rex.ui.pick = function(prompt)
    assert(prompt.title == "Choose the body typeface" and #prompt.items == 4)
    local log = assert(io.open(os.getenv("HOME") .. "/picker.log", "a"))
    log:write(prompt.title, "\n")
    log:close()
    return prompt.items[4].id
end
require("r1_picker")
LUA

expect_face() {
    expected=$1
    shift
    actual=$("$scratch/fontfind" -server "$address" "$@")
    if [ "$actual" != "$expected" ]; then
        echo "Expected '$expected', got '$actual'" >&2
        exit 1
    fi
}

expect_error() {
    expected=$1
    shift
    if "$scratch/fontfind" -server "$address" "$@" > "$scratch/out" 2> "$scratch/err"; then
        echo "Unexpected selection for $*" >&2
        exit 1
    else
        test "$?" -eq 1
    fi
    test ! -s "$scratch/out"
    cat "$scratch/err"
    grep -Fq "$expected" "$scratch/err"
}

start_r2_server
r2_rex do ./receiver.lua label=project prefer=face-2 --all --for 10s --fail-fast \
    > "$scratch/project.log" 2>&1 &
pid_project=$!
r2_rex do ./receiver.lua label=system prefer=face-1 --all --for 15s --fail-fast \
    > "$scratch/system.log" 2>&1 &
pid_system=$!
r2_rex do ./receiver.lua label=missing prefer=face-99 --all --for 15s --fail-fast \
    > "$scratch/missing.log" 2>&1 &
pid_missing=$!
for label in project system missing; do
    wait_for grep -qs "^listening as $label$" "$scratch/$label.log"
done
project=$(client_id project)
system=$(client_id system)
missing=$(client_id missing)

expect_face 'face-2  Example Serif (Project)' -client "$project"
echo "PASS R2.15  Project receiver chose face-2"
expect_face 'face-1  Example Serif (System)' -client "$system"
echo "PASS R2.16  System receiver chose face-1"

expect_face 'face-3  Libertinus Serif (System)' -prefer face-3 -client "$project" -rex "$scratch/no-rex"
test "$(grep -c '^request ' "$scratch/project.log")" -eq 1
echo "PASS R2.17  Local preference bypassed Rex"
expect_face 'face-2  Example Serif (Project)' -prefer face-99 -client "$project"
test "$(grep -c '^request ' "$scratch/project.log")" -eq 2
echo "PASS R2.18  Missing local preference asked the supervisor once"

expect_error 'tool: input required for "font.body"' -client "$missing"
test ! -s "$scratch/picker.log"
echo "PASS R2.19  Unanswered selection without a picker"
expect_face 'face-4  Noto Serif (Google Fonts)' -client "$missing" -fallback-picker
test "$(grep -c '^request ' "$scratch/missing.log")" -eq 2
test "$(wc -l < "$scratch/picker.log")" -eq 1
echo "PASS R2.20  One fallback after unhandled"
expect_face 'face-2  Example Serif (Project)' -client "$project" -fallback-picker
test "$(wc -l < "$scratch/picker.log")" -eq 1
echo "PASS R2.21  Supervisor answer skipped the picker"

# Keep the server up and the picker working while the project client leaves.
wait "$pid_project"
expect_error 'Rex picker failed: tyse.font.select' -client "$project" -fallback-picker
grep -Fq "$project" "$scratch/err"
test "$(wc -l < "$scratch/picker.log")" -eq 1
echo "PASS R2.22  Disconnected supervisor stopped delegation"
echo "R2.23–R2.25 covered by the offline Go tests above"
expect_face 'face-4  Noto Serif (Google Fonts)'
test "$(wc -l < "$scratch/picker.log")" -eq 2
echo "PASS R2.26  No supervisor uses the original R1.B picker"

wait "$pid_system"
wait "$pid_missing"
wait "$server"
