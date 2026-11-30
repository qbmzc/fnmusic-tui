package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/player"
)

func TestSpectrumRendersPlaybackDataWithoutOverflow(t *testing.T) {
	model := New(nil, nil, false)
	model.queue, model.current, model.position, model.duration = DemoTracks(), 0, 42, 100
	frame := player.SpectrumFrame{
		Levels: make([]float64, player.SpectrumBands),
		Peaks:  make([]float64, player.SpectrumBands),
	}
	for index := range frame.Levels {
		frame.Levels[index] = 0.3
		frame.Peaks[index] = 0.7
	}
	frame.Levels[player.SpectrumBands/2] = 1
	frame.Peaks[player.SpectrumBands/2] = 1
	data, _ := json.Marshal(frame)
	message := eventMsg{event: player.Event{Event: "client-message", Args: []string{"fnmusic-spectrum", string(data)}}, open: true}
	result, _ := model.Update(message)
	model = result.(Model)
	for _, size := range [][2]int{{48, 18}, {48, 24}, {80, 24}, {110, 30}, {160, 36}, {240, 40}, {320, 44}} {
		model.width, model.height = size[0], size[1]
		rows := strings.Split(ansi.Strip(model.View().Content), "\n")
		if len(rows) > model.height {
			t.Fatal("spectrum overflowed terminal height")
		}
		for _, row := range rows {
			if ansi.StringWidth(row) > model.width {
				t.Fatalf("spectrum overflowed width %d: %q", model.width, row)
			}
		}
		view := strings.Join(rows, "\n")
		if model.height < 22 {
			if strings.Contains(view, "音频频谱") {
				t.Fatal("short terminal must hide the spectrum instead of squashing it")
			}
			continue
		}
		chart := strings.Join(rows[model.layout().bodyHeight+5:], "\n")
		bottom := rows[model.layout().bodyHeight+5+model.layout().spectrumHeight]
		if strings.HasPrefix(bottom, "   ") || strings.HasSuffix(bottom, "   ") || ansi.StringWidth(bottom) != model.width {
			t.Fatalf("spectrum did not fill the available width: %q", bottom)
		}
		if !strings.Contains(chart, "█") || !strings.Contains(chart, "▔") || !strings.Contains(chart, "低频") || model.position != 42 {
			t.Fatalf("spectrum lost bars, peaks or axis: %q", chart)
		}
	}
	model.paused = true
	rows := strings.Split(ansi.Strip(model.View().Content), "\n")
	if strings.Contains(strings.Join(rows[model.layout().bodyHeight+5:], "\n"), "█") {
		t.Fatal("paused playback should not display active spectrum peaks")
	}
	result, command := model.Update(tea.KeyPressMsg{Code: 'V'})
	model = result.(Model)
	if command == nil || !model.spectrumHidden {
		t.Fatal("V did not toggle the mpv spectrum filter")
	}
	if strings.Contains(ansi.Strip(model.View().Content), "音频频谱") {
		t.Fatal("hidden spectrum is still visible")
	}
}
