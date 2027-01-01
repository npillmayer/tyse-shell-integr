-- R2.A echoes without registration. Pass prefer=face-2 for R2.B.
local label = rex.args.label or "tyse-r2"
local preferred = rex.args.prefer
local count = 0

local function call(method, args)
    local _, err = rex.call(method, args)
    if err then error(method .. ": " .. tostring(err), 0) end
end

-- Rex checks the advertised JSON Schema before delivering a font request.
local font_action = {
    name = "tyse.font.select",
    kind = "client",
    title = "Select the project's preferred font",
    args = {
        type = "object",
        required = { "key", "text", "options" },
        properties = {
            key = { type = "string", minLength = 1 },
            text = { type = "string", minLength = 1 },
            subject = { type = "string" },
            options = {
                type = "array", minItems = 1,
                items = {
                    type = "object",
                    required = { "id", "label" },
                    properties = {
                        id = { type = "string", minLength = 1 },
                        label = { type = "string", minLength = 1 },
                        description = { type = "string" },
                    },
                },
            },
        },
    },
}

local function select_font(args, reply)
    -- Validate ID uniqueness before making any choice, even for the first row.
    local offered = {}
    for _, option in ipairs(args.options) do
        if offered[option.id] then
            reply.error = { code = "refused", message = "duplicate font ID" }
            return
        end
        offered[option.id] = true
    end
    -- Apply the same book policy as R1.B. A policy miss permits delegation.
    if args.key == "font.body" and args.subject == "book" and offered[preferred] then
        reply.result = { outcome = "answered", answer = { selected = preferred } }
    else
        reply.result = { outcome = "unhandled" }
    end
end

local expected = preferred and font_action.name or "tyse.echo"
local function receive(_, event)
    print("request " .. rex.json.encode(event))
    local reply = { call_id = assert(event.call_id, "missing call_id") }
    if event.action ~= expected then
        reply.error = { code = "not_supported", message = "expected " .. expected }
    elseif preferred then
        select_font(event.args, reply)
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
    call("client.keymap", { actions = { font_action }, server_actions = "none" })
end
call("client.set_label", { label = label })
print("listening as " .. label)
