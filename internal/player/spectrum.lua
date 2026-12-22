local utils = require("mp.utils")
local enabled = true
local configured = nil
local levels = {}
local peaks = {}
local holds = {}
local bands = 120
local groupSize = 20
local groups = bands / groupSize
local upperFrequency = 12000

local function publish(clear)
    local metadata = {}
    for group = 1, groups do
        metadata[group] = mp.get_property_native("af-metadata/fnmusic-spectrum-" .. group) or {}
    end
    local channels = mp.get_property_number("audio-params/channel-count", 0)
    for index = 1, bands do
        local value = 0
        if not clear then
            local group = math.floor((index - 1) / groupSize) + 1
            local channel = channels + (index - 1) % groupSize + 1
            local db = tonumber(metadata[group]["lavfi.astats." .. channel .. ".RMS_level"]) or -100
            value = math.max(0, math.min(1, (db + 60) / 54))
            value = math.max(value, (levels[index] or 0) - 0.1)
        end
        levels[index] = value
        if clear then
            peaks[index], holds[index] = 0, 0
        elseif value >= (peaks[index] or 0) then
            peaks[index], holds[index] = value, 5
        elseif (holds[index] or 0) > 0 then
            holds[index] = holds[index] - 1
        else
            peaks[index] = math.max(value, peaks[index] - 0.035)
        end
    end
    mp.commandv("script-message", "fnmusic-spectrum", utils.format_json({levels = levels, peaks = peaks, upper = upperFrequency}))
end

local function configure()
    if not enabled then return end
    local params = mp.get_property_native("audio-params")
    if not params then return end
    local channels, rate, layout = params["channel-count"], params.samplerate, params.channels
    if not channels or not rate or not layout then return end
    local key = channels .. ":" .. rate .. ":" .. layout
    if configured == key then return end

    local mono, dry = {}, {}
    for channel = 0, channels - 1 do
        mono[#mono + 1] = string.format("%.8f*c%d", 1 / channels, channel)
        dry[#dry + 1] = "c" .. channel .. "=c" .. channel
    end
    local upper = math.min(12000, rate * 0.45)
    upperFrequency = upper
    for group = 1, groups do
        local outputs, inputs, graph = "[dry]", "[dry]", {}
        for band = 1, groupSize do
            local index = (group - 1) * groupSize + band
            outputs = outputs .. "[b" .. band .. "]"
            inputs = inputs .. "[p" .. band .. "]"
            local frequency = 60 * (upper / 60) ^ ((index - 1) / (bands - 1))
            graph[#graph + 1] = "[b" .. band .. "]pan=mono|c0=" .. table.concat(mono, "+")
                .. ",bandpass=f=" .. frequency .. ":t=o:w=1[p" .. band .. "]"
        end
        table.insert(graph, 1, "asplit=" .. (groupSize + 1) .. outputs)
        graph[#graph + 1] = inputs .. "amerge=inputs=" .. (groupSize + 1)
            .. ",astats=metadata=1:reset=1:measure_perchannel=RMS_level:measure_overall=none"
            .. ",pan=" .. layout .. "|" .. table.concat(dry, "|")
        if not mp.commandv("af", "add", "@fnmusic-spectrum-" .. group .. ":lavfi=[" .. table.concat(graph, ";") .. "]") then return end
    end
    configured = key
end

mp.register_event("start-file", function()
    configured = nil
    upperFrequency = 12000
    publish(true)
end)
mp.register_event("file-loaded", configure)
mp.register_event("end-file", function() publish(true) end)
mp.observe_property("audio-params", "native", configure)
mp.observe_property("pause", "bool", function(_, paused)
    if paused then publish(true) end
end)
mp.register_script_message("fnmusic-spectrum-toggle", function()
    enabled = not enabled
    if enabled then
        configure()
    else
        for group = 1, groups do
            mp.commandv("af", "remove", "@fnmusic-spectrum-" .. group)
        end
        configured = nil
        publish(true)
    end
end)
mp.add_periodic_timer(0.075, function()
    if enabled and not mp.get_property_bool("pause", false)
        and not mp.get_property_bool("idle-active", true) then
        configure()
        if configured then publish(false) end
    end
end)
