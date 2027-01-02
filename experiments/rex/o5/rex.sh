# Common CLI setup. Prefer the selected CLI, then the bundled Mac CLI.
if ! command -v rex >/dev/null 2>&1; then
    PATH="/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS:$PATH"
    export PATH
fi
command -v rex >/dev/null || { echo "Add the Rex CLI to PATH first" >&2; return 1; }
command -v jq >/dev/null || { echo "Install jq first" >&2; return 1; }

rx() {
    if [ -n "${O5_SERVER:-}" ]; then
        rex --autostart=false -S "$O5_SERVER" "$@"
    else
        rex --autostart=false "$@"
    fi
}
