#!/bin/sh
# R3 fixture. No project files are read or changed.
set -eu

case ${1:-} in
    prepare)
        jq -cn --arg preferred "${2:-face-2}" \
            '{project:"book", font:{key:"font.body", preferred:$preferred}}'
        ;;
    finish)
        # Accept exactly one decision for this book and an offered face ID.
        jq -ces --slurpfile question "$(dirname "$0")/../r1/candidates.json" '
            if length != 1 then error("expected one decision") else .[0] end
            | .font.selected as $id
            | if .project == $question[0].subject and .font.key == $question[0].key
                 and any($question[0].options[]; .id == $id)
              then {outcome:"prepared", project:.project, body_font:$id}
              else error("invalid project, font key or selected ID") end'
        ;;
    *)
        echo "Usage: hugo-adapter.sh prepare [preferred-id] | finish" >&2
        exit 2
        ;;
esac
