-- R1.A. Load this file from the Rex server's init.lua.
-- Only descriptions cross the CLI boundary. The caller owns the font resources.

local function nonempty(value)
    return type(value) == "string" and value ~= ""
end

local function picker_items(options)
    if #options == 0 or #options > 2000 then
        error("tyse_pick_font: expected 1 to 2000 options", 0)
    end

    local items, offered = {}, {}
    for i, option in ipairs(options) do
        if type(option) ~= "table" or not nonempty(option.id)
            or not nonempty(option.label)
            or (option.description ~= nil and type(option.description) ~= "string") then
            error("tyse_pick_font: invalid option at index " .. i, 0)
        end
        if offered[option.id] then
            error("tyse_pick_font: duplicate option ID at index " .. i, 0)
        end
        offered[option.id] = true
        items[i] = {
            id = option.id,
            title = option.label,
            subtitle = option.description,
        }
    end
    return items, offered
end

rex.action{
    name = "tyse_pick_font",
    title = "Choose a typeface",
    args = {
        key = "string",
        text = "string",
        subject = "string?",
        options = "array",
    },
    run = function(_, args)
        if not nonempty(args.key) or not nonempty(args.text) then
            error("tyse_pick_font: key and text must be nonempty", 0)
        end

        local items, offered = picker_items(args.options)
        local id, reason, detail = rex.ui.pick{
            title = args.text,
            items = items,
            timeout = 45,
        }

        if id ~= nil then
            if not offered[id] then
                error("tyse_pick_font: picker returned an unknown ID", 0)
            end
            return { outcome = "answered", answer = { selected = id } }
        end
        if reason == "cancelled" then
            return { outcome = "dismissed" }
        elseif reason == "no_client" then
            return { outcome = "unavailable", reason = reason }
        elseif reason == "timeout" or reason == "unsupported" or reason == "busy" then
            return { outcome = reason }
        end
        return { outcome = "failed", reason = reason, detail = detail }
    end,
}
