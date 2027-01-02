# Rex CLI wraps terminal events inside both session and block envelopes.
select(.type == "session_event" and .payload.session_id == $session)
| .payload.event | select(.type == "block_event")
| .payload | select(.block_id == $block and .creator_name == "com.superlogical.terminal")
| select(.name == "program_status_changed" or .name == "program_status_removed")
| {event: .name} + .payload
