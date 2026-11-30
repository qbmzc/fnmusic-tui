package ui

import (
	"strings"
	"testing"

	"fnmusic-tui/internal/player"
)

func TestOutputLossPreservesTrackQueueAndProgress(t *testing.T) {
	model := New(nil, nil, false)
	model.queue, model.current, model.position = DemoTracks(), 2, 42
	model.mode = 2
	updated, command := model.Update(eventMsg{event: player.Event{Event: "client-message", Args: []string{"fnmusic-output-disconnected"}}, open: true})
	model = updated.(Model)
	if command == nil || !model.paused || model.current != 2 || model.position != 42 || len(model.queue) != 8 || model.mode != 2 {
		t.Fatal("headphone disconnect should only pause playback and continue listening for events")
	}
	if !strings.Contains(model.status, "已暂停") || !strings.Contains(model.status, "Space") {
		t.Fatal("output loss should explain the pause and manual resume action")
	}
}
