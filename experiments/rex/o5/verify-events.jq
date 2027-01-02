# Check meaningful changes and removals without assuming event batch sizes.
def change($id; $state; $pct):
    any(.[]; .event=="program_status_changed" and .id==$id and
        .record.app=="tyse-hugo" and .record.state==$state and .record.progress==$pct);
def removed($id):
    any(.[]; .event=="program_status_removed" and (.ids | index($id)) != null);

# Starting with the pre-run snapshot, apply changes in order. Match records
# by ID and ignore process-owner and time metadata that can change on exit.
def index_records:
    reduce .records[] as $r ({}; .[$r.id // ""] = $r);
def stable: with_entries(.value |= {app,title,state,msg,progress});
def replay:
    reduce .[] as $event ($before[0] | index_records;
        if $event.event == "program_status_changed" then .[$event.id] = $event.record
        else reduce $event.ids[] as $id (.; del(.[$id])) end);

(if $mode=="tree" then "book" else "" end) as $id |
{success:"done",failed:"error",cancelled:"idle",timeout:"error"}[$outcome] as $state |
if $mode=="off" then length == 0
else
    (replay | stable) == ($after[0] | index_records | stable) and
    change($id; "working"; null) and change($id; $state; null) and
    (if $mode=="tree" and any($before[0].records[]; .id == "book") then removed("book") else true end) and
    (if $scenario=="siblings" then
        change("book/1";"working";35) and change("book/2";"working";80) and
        removed("book/1") and removed("book/2")
     else
        change($id;"working";25) and change($id;"working";50) and change($id;"working";100) and
        (if $mode=="tree" then
            change("book/2/1/1";"error";null) and change("book/2";"working";42) and
            removed("book/2/1/1") and removed("book/2/1/2") and removed("book/2/1") and
            removed("book/1") and removed("book/2") and removed("book/3")
         else all(.[] | select(.event=="program_status_changed"); .id=="") end)
     end)
end
