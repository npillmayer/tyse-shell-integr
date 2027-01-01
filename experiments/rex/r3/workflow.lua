-- R3.A passes the preference to fontfind. R3.B answers a running fontfind.
local adapter = rex.args.adapter or "./hugo-adapter.sh"
local fontfind = rex.args.fontfind
local timeout = rex.args.timeout or 5
local mode = rex.args.mode or "sequential"
local function nonempty(value)
    return type(value) == "string" and value ~= ""
end

assert(nonempty(adapter), "adapter must be an executable path")
assert(nonempty(fontfind), "supply fontfind=<path to the R1 executable>")
assert(type(timeout) == "number" and timeout > 0, "timeout must be positive seconds")
assert(mode == "sequential" or mode == "supervised", "unknown workflow mode")
if mode == "supervised" then
    assert(nonempty(rex.args.server), "supply server=<same address as rex -S>")
    if rex.args.local_prefer ~= nil then
        assert(nonempty(rex.args.local_prefer), "local_prefer must be a nonempty ID")
    end
end

local function decode(stage, result, err)
    if not result then error(stage .. " could not start: " .. err, 0) end
    if result.stderr ~= "" then io.stderr:write(stage .. ": " .. result.stderr) end
    if result.timed_out then error(stage .. " timed out", 0) end
    if not result.ok then error(stage .. " exited with status " .. result.code, 0) end

    local value, problem = rex.json.decode(result.stdout)
    if problem then error(stage .. " returned invalid JSON: " .. problem, 0) end
    if type(value) ~= "table" then error(stage .. " expected a JSON object", 0) end
    return value
end

local function run(stage, argv, input)
    return decode(stage, rex.exec(argv, { stdin = input, timeout = timeout }))
end

local prepare = { adapter, "prepare" }
if rex.args.prefer ~= nil then
    assert(nonempty(rex.args.prefer), "prefer must be a nonempty ID")
    table.insert(prepare, rex.args.prefer)
end
local plan = run("prepare", prepare)
if not nonempty(plan.project) or type(plan.font) ~= "table"
    or not nonempty(plan.font.key) or not nonempty(plan.font.preferred) then
    error("prepare returned an invalid font requirement", 0)
end

local function finish(choice)
    if not nonempty(choice.selected) then
        error("fontfind returned no selected ID", 0)
    end
    local request = assert(rex.json.encode({
        project = plan.project,
        font = { key = plan.font.key, selected = choice.selected },
    }))
    local publication = run("finish", { adapter, "finish" }, request)
    if publication.outcome ~= "prepared" or publication.project ~= plan.project
        or publication.body_font ~= choice.selected then
        error("finish returned an inconsistent publication", 0)
    end
    return publication
end

if mode == "sequential" then
    -- On a local miss, fail the picker call without opening a native prompt.
    return finish(run("fontfind", {
        fontfind, "-prefer", plan.font.preferred, "-json", "-rex", "false",
    }))
end

-- R3.B. This script's connection is both the parent and the receiver.
local font = dofile("../r2/font_policy.lua")
local function trace(message)
    if rex.args.trace then io.stderr:write(message .. "\n") end
end

local function call(method, args)
    local result, err = rex.call(method, args)
    if err then error(method .. ": " .. tostring(err), 0) end
    return result
end

-- rex.client_id names a target selected by -C. Discover our own ID by label.
local function identify()
    local label = "tyse-r3-" .. os.tmpname():match("[^/]+$")
    call("client.set_label", { label = label })
    local id
    for _, client in ipairs(call("client.list", {}).clients) do
        if client.connection_state == "connected" and client.info.label == label then
            assert(not id, "ambiguous workflow label")
            id = client.client_id
        end
    end
    assert(nonempty(id), "workflow client not found")
    trace("registered " .. id .. " " .. label)
    return id
end

local child
rex.on("client_perform_requested", function(_, event)
    local reply = { call_id = assert(event.call_id) }
    trace("request " .. event.action .. " " .. event.call_id
        .. (child:running() and " running" or " exited"))
    if event.action ~= font.action.name then
        reply.error = { code = "not_supported", message = "expected " .. font.action.name }
    else
        font.select(event.args, reply, plan.project, plan.font.key, plan.font.preferred)
    end
    call("client.reply", reply)
    local answer = reply.result and reply.result.answer
    trace("replied " .. (reply.result and reply.result.outcome or reply.error.code)
        .. " " .. event.call_id .. (answer and " " .. answer.selected or ""))
end)
call("client.keymap", { actions = { font.action }, server_actions = "none" })
local argv = { fontfind, "-server", rex.args.server, "-client", identify(), "-json" }
if rex.args.local_prefer then
    table.insert(argv, "-prefer")
    table.insert(argv, rex.args.local_prefer)
end

-- Start at script scope so the process survives individual callbacks.
-- Blocking in wait() here would prevent Rex from dispatching the request.
child = assert(rex.exec.start(argv, { timeout = timeout }))
trace("started " .. child.pid)
local reported_wait = false
rex.every(0.02, function()
    if child:running() then
        if not reported_wait then
            trace("waiting " .. child.pid)
            reported_wait = true
        end
        return
    end
    trace("completed " .. child.pid)
    local ok, err = pcall(function()
        local choice = decode("fontfind", child:wait())
        local publication = finish(choice)
        io.stdout:write(assert(rex.json.encode(publication)) .. "\n")
    end)
    if not ok then io.stderr:write(tostring(err) .. "\n") end
    rex.stop(ok and 0 or 1)
end)
