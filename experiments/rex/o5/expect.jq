# Compare full records, excluding Rex's timestamps and process metadata.
# Tuples contain ID, title, state, message and optional percentage.
def actual:
    [.records[] | [(.id // ""), .title, .state, .msg, .progress]] | sort_by(.[0]);
def root($state; $msg; $percent):
    if $mode == "tree" then ["book","Building book",$state,$msg,$percent]
    else ["",null,$state,$msg,$percent] end;
def final:
    {success:   root("done";  "Building book completed"; null),
     failed:    root("error"; "Building book failed"; null),
     cancelled: root("idle";  "Building book cancelled"; null),
     timeout:   root("error"; "Building book timed out"; null)}[$outcome];
def activity:
    { A1: ["Building book",null],
      A2: ["Preparing HTML",null], A3: ["Preparing HTML",25],
      A4: ["Preparing HTML",50], B2: ["Preparing HTML",50],
      A5: ["Discovering fonts",null], B3: ["Discovering fonts",null],
      B4: ["Discovering fonts",null], B5: ["Discovering fonts",null],
      A6: ["Discovering fonts — 147 fonts",null],
      A7: ["Painting pages",null], B6: ["Painting pages",null],
      A8: ["Painting pages",100], A9: ["Writing PDF",null], B7: ["Writing PDF",null],
      S1: ["Building book",null], S2: ["Building book",null],
      S3: ["Building book",null], S4: ["Comparing proofs",null] }[$step];
def children:
    ["book/1","Preparing HTML","done","Preparing HTML completed",null] as $prep |
    ["book/2","Typesetting","working","Typesetting",null] as $render |
    ["book/2/1","Resolving fonts","working","Resolving fonts",null] as $fonts |
    ["book/2/1","Resolving fonts","done","Resolving fonts completed",null] as $resolved |
    if $scenario == "siblings" and $step != "A1" then
        [["book/1","Typesetting","working","Typesetting",(if $step=="S1" then 25 else 35 end)],
         ["book/2","Typesetting","working","Typesetting",(if $step=="S1" or $step=="S2" then 75 else 80 end)]]
    elif $step=="B2" or $step=="A5" then [$prep]
    elif $step=="B3" then [$prep,$render,$fonts]
    elif $step=="B4" then [$prep,$render,$fonts,
        ["book/2/1/1","Project fonts","error","Project fonts failed",null],
        ["book/2/1/2","System fonts","working","System fonts",null]]
    elif $step=="B5" or $step=="A6" or $step=="A7" then [$prep,$render,$resolved]
    elif $step=="B6" then
        [$prep,["book/2","Typesetting","working","Painting pages",42],$resolved]
    elif $step=="A8" then
        [$prep,["book/2","Typesetting","working","Painting pages",100],$resolved]
    elif $step=="A9" then
        [$prep,["book/2","Typesetting","working","Writing PDF",null],$resolved]
    elif $step=="B7" then [$prep,
        ["book/2","Typesetting","done","Typesetting completed",null],
        ["book/3","Validating PDF","working","Validating PDF",null]]
    else [] end;

if $mode == "off" then actual == []
elif $step == "A0" then true # Baseline may include a previous command's final record.
else
    (if $step=="A10" or $step=="A11" or $step=="S5" then [final]
     else [root("working"; activity[0]; activity[1])] + (if $mode=="tree" then children else [] end)
     end) as $want |
    if $step=="A11" and $outcome=="cancelled" and actual==[] then true
    elif actual == $want and all(.records[]; .app == "tyse-hugo") then true
    else error("expected \($want), received \(actual)") end
end
