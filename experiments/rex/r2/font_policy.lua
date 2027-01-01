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

local function select_font(args, reply, project, key, preferred)
    -- Validate ID uniqueness before making any choice, even for the first row.
    local offered = {}
    for _, option in ipairs(args.options) do
        if offered[option.id] then
            reply.error = { code = "refused", message = "duplicate font ID" }
            return
        end
        offered[option.id] = true
    end
    -- A policy miss permits delegation.
    if args.key == key and args.subject == project and offered[preferred] then
        reply.result = { outcome = "answered", answer = { selected = preferred } }
    else
        reply.result = { outcome = "unhandled" }
    end
end

return { action = font_action, select = select_font }
