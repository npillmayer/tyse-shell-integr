-- R2.A echoes without registration. Pass prefer=face-2 for R2.B.
local label = rex.args.label or "tyse-r2"
local preferred = rex.args.prefer
local count = 0

local function call(method, args)
    local _, err = rex.call(method, args)
    if err then error(method .. ": " .. tostring(err), 0) end
end

local font = preferred and require("font_policy")
local expected = preferred and font.action.name or "tyse.echo"
local function receive(_, event)
    print("request " .. rex.json.encode(event))
    local reply = { call_id = assert(event.call_id, "missing call_id") }
    if event.action ~= expected then
        reply.error = { code = "not_supported", message = "expected " .. expected }
    elseif preferred then
        font.select(event.args, reply, "book", "font.body", preferred)
    elseif type(event.args) ~= "table" or type(event.args.message) ~= "string" then
        reply.error = { code = "refused", message = "expected a string message" }
    else
        count = count + 1
        reply.result = { message = event.args.message, count = count }
    end
    -- The connection that received this call must send its reply.
    call("client.reply", reply)
    print("replied " .. rex.json.encode(reply))
end

rex.on("client_joined", function(_, event)
    print("joined " .. event.client.client_id)
end)
rex.on("client_perform_requested", receive)
if preferred ~= nil then
    assert(type(preferred) == "string" and preferred ~= "", "prefer must be a nonempty ID")
    call("client.keymap", { actions = { font.action }, server_actions = "none" })
end
call("client.set_label", { label = label })
print("listening as " .. label)
