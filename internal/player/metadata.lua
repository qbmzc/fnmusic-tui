mp.register_event("file-loaded", function()
    local metadata = mp.get_property_native("user-data/fnmusic-metadata")
    if not metadata then return end
    if metadata.title and metadata.title ~= "" then
        mp.set_property("force-media-title", metadata.title)
        mp.set_property("metadata/by-key/title", metadata.title)
    end
    if metadata.artist and metadata.artist ~= "" then
        mp.set_property("metadata/by-key/artist", metadata.artist)
    end
    if metadata.album and metadata.album ~= "" then
        mp.set_property("metadata/by-key/album", metadata.album)
    end
end)
