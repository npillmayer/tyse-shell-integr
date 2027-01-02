-- O5.C. Run with rex do -s SESSION ./observe.lua target=BLOCK [root=book].
-- A session subscription can hear many terminals. Restrict both the source
-- and the record namespace before deriving any reactions.
local target = assert(rex.args.target, "supply target=<full block ID>")
local app = rex.args.app or "tyse-hugo"
local root = rex.args.root or ""
local mode = rex.args.mode or "reactions"
assert(type(target) == "string" and target:match("^block:.+"), "expected a full block ID")
assert(type(app) == "string" and app ~= "", "expected an application ID")
assert(type(root) == "string" and not root:match("/$"), "invalid root")
assert(mode == "trace" or mode == "reactions" or mode == "both", "invalid mode")

local session = assert(rex.session_id, "specify a session with -s")
local records = {}
local latest

local function emit(line)
    line.session_id, line.block_id = session, target
    io.stdout:write(assert(rex.json.encode(line)) .. "\n")
    io.stdout:flush()
end

local function selected(id)
    return id == root or (root ~= "" and id:sub(1, #root + 1) == root .. "/")
end

local function matches(record)
    return (record.app or record.effective_app) == app
end

-- Keep only status fields. The foreground PID, clock and terminal metadata
-- do not determine the meaning of a transition.
local function status(record)
    return {
        app = record.app or record.effective_app, state = record.state,
        title = record.title, msg = record.msg, progress = record.progress,
    }
end

local function summary(line)
    local active, failed = 0, 0
    for id, record in pairs(records) do
        if id ~= root then
            if record.state == "working" then active = active + 1 end
            if record.state == "error" then failed = failed + 1 end
        end
    end
    line.active_children, line.failed_children = active, failed
    line.latest = latest
    return line
end

local function react(name, id, record)
    if mode == "trace" then return end
    emit(summary({
        kind = "reaction", reaction = name, id = id, state = record.state,
        title = record.title, msg = record.msg, progress = record.progress,
    }))
end

local transitions = {
    working = "started", done = "completed", error = "failed", idle = "idle",
}

local function changed(ctx, ev)
    if ctx.session_id ~= session or ctx.block_id ~= target then return end
    local id = ev.id or ""
    if not selected(id) then return end
    if not matches(ev.record) then
        -- A different application replaced a record we used to follow.
        records[id] = nil
        if latest == id then latest = nil end
        return
    end
    local old, current = records[id], status(ev.record)
    records[id], latest = current, id  -- A report replaces every field.
    if mode ~= "reactions" then
        emit(summary({ kind = "trace", event = ev.name, id = id,
                       reason = ev.reason, record = current }))
    end

    local prefix = id == root and "build_" or "operation_"
    if not old or old.state ~= current.state then
        local transition = transitions[current.state]
        if transition then react(prefix .. transition, id, current) end
    elseif current.state == "working" and current.progress == nil
            and (old.msg ~= current.msg or old.progress ~= nil) then
        react(prefix .. "activity", id, current)
    end
    if current.progress ~= nil and (not old or old.progress ~= current.progress) then
        react(prefix .. "progress", id, current)
    end
end

local function removed(ctx, ev)
    if ctx.session_id ~= session or ctx.block_id ~= target then return end
    local ids, retired = {}, {}
    for _, id in ipairs(ev.ids) do
        local old = records[id]
        if old then
            ids[#ids + 1] = id
            records[id] = nil
            if latest == id then latest = nil end
            if id ~= root and old.state == "error" then retired[id] = old end
        end
    end
    if #ids > 0 and mode ~= "reactions" then
        emit(summary({ kind = "trace", event = ev.name, ids = ids, reason = ev.reason }))
    end
    for _, id in ipairs(ids) do
        if retired[id] then react("operation_retired", id, retired[id]) end
    end
end

rex.on("terminal.program_status_changed", changed)
rex.on("terminal.program_status_removed", removed)

-- In the disposable test session a new control connection provides a
-- synchronization point. Expose the local table without re-querying Rex.
if rex.args.probe then
    rex.on("client_connected", function(_, ev)
        emit(summary({ kind = "probe", client_id = ev.client_id, records = records }))
    end)
end

-- A late attachment learns existing state without announcing old results.
local initial = assert(rex.block.call("com.superlogical.terminal", "program_status",
                                      { block_id = target }))
for _, record in ipairs(initial.records) do
    local id = record.id or ""
    if selected(id) and matches(record) then records[id] = status(record) end
end
if mode ~= "reactions" then
    emit(summary({ kind = "snapshot", records = records }))
end
