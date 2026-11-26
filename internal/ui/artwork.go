package ui

import (
	"context"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
)

type coverMsg struct {
	guid string
	data []byte
	err  error
}

func (m Model) loadCover(track feiniu.Track) tea.Cmd {
	coverID := track.CoverID
	if coverID == "" {
		coverID = track.Album.CoverID
	}
	if runtime.GOOS != "darwin" || coverID == "" {
		return nil
	}
	return func() tea.Msg {
		data, err := m.api.Cover(context.Background(), coverID)
		return coverMsg{track.GUID, data, err}
	}
}
