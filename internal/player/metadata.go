package player

import _ "embed"

//go:embed metadata.lua
var metadataScript string

type MediaMetadata struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
}

func (p *MPV) SetMetadata(metadata MediaMetadata) error {
	return p.Command("set_property", "user-data/fnmusic-metadata", metadata)
}
