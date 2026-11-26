package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/update"
)

type updateMsg struct {
	release *update.Release
	err     error
}

func (m Model) WithVersion(label, version string) Model {
	m.buildLabel, m.version = label, version
	return m
}

func (m Model) checkUpdate() tea.Cmd {
	if m.version == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		release, err := update.New().Check(ctx, m.version)
		return updateMsg{release, err}
	}
}
