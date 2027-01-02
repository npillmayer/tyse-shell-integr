# Ignore process metadata. Compare the ordered changes from two independent
# clients, including reason, block, record identity and removals.
def event:
    if .event == "program_status_changed" then
        {event, id, reason, record:(.record | {app,state,msg,title,progress})}
    else {event, ids, reason} end;
def require_condition($ok; $message): if $ok then . else error($message) end;
def reactions($name): [.[] | select(.reaction == $name)];

require_condition(all(.[]; .block_id==$block and .session_id==$session); "wrong source") |
require_condition([.[] | select(.kind=="trace") | event] == ($cli | map(event)); "CLI trace mismatch") |
if $mode == "off" then length == 0
else
    (if $mode == "flat" then "" else "book" end) as $root |
    {success:"build_completed", failed:"build_failed", cancelled:"build_idle", timeout:"build_failed"}[$outcome] as $final |
    {success:"completed", failed:"failed", cancelled:"cancelled", timeout:"timed out"}[$outcome] as $message |
    require_condition([.[] | select(.reaction=="build_started" or .reaction=="build_completed" or
        .reaction=="build_failed" or .reaction=="build_idle") | [.id,.reaction]]
        == [[$root,"build_started"], [$root,$final]]; "wrong root transitions") |
    require_condition(([.[] | select(.kind=="reaction")][-1].reaction == $final)
        and (reactions($final)[0].active_children == 0); "premature root outcome") |
    require_condition(reactions($final)[0].msg == ("Building book " + $message); "wrong outcome message") |
    require_condition(all(.[] | select(.kind=="reaction"); (.reaction | startswith("build_")) == (.id==$root));
        "root and operation reactions confused") |
    if $scenario=="siblings" then
        require_condition([reactions("operation_progress")[] | [.id,.progress,.active_children]] ==
            [["book/1",25,2],["book/2",75,2],["book/1",35,2],["book/2",80,2]]; "sibling progress") |
        require_condition(any(.[]; .reaction=="build_activity" and .latest=="book" and .active_children==2); "latest update")
    else
        require_condition([reactions("build_progress")[] | [.progress,.state]] ==
            [[25,"working"],[50,"working"],[100,"working"]]; "root progress") |
        require_condition([reactions("build_activity")[] | [.msg,.progress]] ==
            [["Preparing HTML",null],["Discovering fonts",null],["Discovering fonts — 147 fonts",null],
             ["Painting pages",null],["Writing PDF",null]]; "phase text or percentage reset") |
        if $mode=="tree" then
            require_condition(any(.[]; .reaction=="operation_completed" and .id=="book/1" and .state=="done"); "child completion") |
            require_condition(any(.[]; .reaction=="operation_failed" and .id=="book/2/1/1" and .failed_children==1); "child error") |
            require_condition(any(.[]; .reaction=="operation_retired" and .id=="book/2/1/1" and .failed_children==0); "child retirement") |
            require_condition(any(.[]; .reaction=="operation_progress" and .id=="book/2" and .progress==42); "nested progress")
        else require_condition(all(.[]; .id == "" or .ids == [""]); "flat record ID") end
    end | true
end
