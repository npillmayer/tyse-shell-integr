-- Offline check only. Run "rex config check ./check_picker.lua" from this
-- directory. Never load this test double into the server's init.lua.
local register, pick = rex.action, rex.ui.pick
local action
rex.action = function(definition)
    assert(action == nil, "expected just one action")
    action = definition
end
require("pick_font")
rex.action = register
assert(action.name == "tyse_pick_font")

local file = assert(io.open("candidates.json", "r"))
local request = rex.json.decode(file:read("*a"))
file:close()

local calls = 0
local function simulate(id, reason, detail)
    rex.ui.pick = function(prompt)
        calls = calls + 1
        assert(prompt.title == request.text and prompt.timeout == 45)
        assert(#prompt.items == 4)
        for i, item in ipairs(prompt.items) do
            local option = request.options[i]
            assert(item.id == option.id and item.title == option.label)
            assert(item.subtitle == option.description)
        end
        return id, reason, detail
    end
    return action.run({}, request)
end

local fonts = request.options
assert(fonts[1].label == fonts[2].label and fonts[1].id ~= fonts[2].id)
local result = simulate("face-2")
assert(result.outcome == "answered" and result.answer.selected == "face-2")
fonts[1], fonts[2], fonts[3], fonts[4] = fonts[4], fonts[3], fonts[2], fonts[1]
assert(simulate("face-2").answer.selected == "face-2")
assert(simulate("face-4").answer.selected == "face-4")
assert(not pcall(simulate, "unknown"))

local outcomes = {
    cancelled = "dismissed", timeout = "timeout", no_client = "unavailable",
    unsupported = "unsupported", busy = "busy", failed = "failed",
}
for reason, expected in pairs(outcomes) do
    local reply = simulate(nil, reason)
    assert(reply.outcome == expected and reply.answer == nil, reason)
    if reason == "no_client" then assert(reply.reason == reason) end
end

local before = calls
fonts[2].id = fonts[1].id
local ok, err = pcall(simulate, "face-2")
assert(not ok and string.find(err, "duplicate option ID at index 2", 1, true))
fonts[2].id = ""
assert(not pcall(simulate, "face-2"))
request.options = {}
assert(not pcall(simulate, "face-2"))
assert(calls == before, "invalid options reached the picker")
rex.ui.pick = pick
print("R1.A simulated picker checks passed")
