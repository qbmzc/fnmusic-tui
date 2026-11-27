package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/update"
)

func TestUpdateNoticePreservesPlaybackAndVersion(t *testing.T) {
	model := New(nil, nil, false).WithVersion("0.1.0-dev abc1234", "0.1.0-dev")
	model.queue, model.current, model.position, model.loading = DemoTracks(), 2, 42, false
	for _, message := range []updateMsg{
		{release: &update.Release{Version: "v0.2.0"}},
		{err: errors.New("offline")}, {},
	} {
		result, command := model.Update(message)
		updated := result.(Model)
		if command != nil || updated.current != 2 || updated.position != 42 || len(updated.queue) != 8 {
			t.Fatal("update check changed playback")
		}
		view := updated.View()
		if !strings.Contains(ansi.Strip(view.Content), "0.1.0-dev") {
			t.Fatal("version is not visible")
		}
		if view.WindowTitle != "fnmusic-tui 0.1.0-dev" {
			t.Fatalf("window title must only contain the short version: %q", view.WindowTitle)
		}
		if message.release != nil && !strings.Contains(updated.updateNotice, "fnmusic-tui update") {
			t.Fatal("new release should offer the update command")
		}
		if message.err != nil && updated.updateNotice == "" {
			t.Fatal("failed check was silently ignored")
		}
	}
}
