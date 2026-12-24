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
		if !strings.Contains(chart, "█") || !strings.Contains(chart, "●") || !strings.Contains(chart, "低频") || model.position != 42 {
			t.Fatalf("spectrum lost bars, peaks or axis: %q", chart)
		}
	}
	model.paused = true
	rows := strings.Split(ansi.Strip(model.View().Content), "\n")
	pausedChart := strings.Join(rows[model.layout().bodyHeight+5:], "\n")
	if strings.Contains(pausedChart, "█") || strings.Contains(pausedChart, "●") {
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

func TestSpectrumHoverAndRippleInteraction(t *testing.T) {
	model := New(nil, nil, false)
	model.width, model.height, model.current, model.duration, model.loading = 110, 30, 0, 100, false
	model.queue = DemoTracks()[:1]
	frame := player.SpectrumFrame{
		Levels: make([]float64, player.SpectrumBands),
		Peaks:  make([]float64, player.SpectrumBands),
		Upper:  12000,
	}
	for index := range frame.Levels {
		frame.Levels[index] = 0.6
		frame.Peaks[index] = 0.6
	}
	data, _ := json.Marshal(frame)
	result, command := model.Update(eventMsg{event: player.Event{Event: "client-message", Args: []string{"fnmusic-spectrum", string(data)}}, open: true})
	model = result.(Model)
	if command == nil || !model.spectrumAnim.ticking {
		t.Fatal("spectrum frame did not start the animation tick")
	}
	if model.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("visible spectrum must enable hover mouse events")
	}
	layout := model.layout()
	chartY := layout.bodyHeight + 6
	result, _ = model.Update(tea.MouseMotionMsg{X: 2, Y: chartY})
	model = result.(Model)
	if model.spectrumAnim.hover != 0 {
		t.Fatalf("hover column = %d, want 0", model.spectrumAnim.hover)
	}
	hoverView := ansi.Strip(model.View().Content)
	if !strings.Contains(hoverView, "63 Hz") || !strings.Contains(hoverView, "60%") {
		t.Fatalf("hover tooltip lost frequency or level: %q", hoverView)
	}
	chartRows := strings.Split(hoverView, "\n")[chartY : chartY+layout.spectrumHeight]
	if !strings.Contains(chartRows[0], "·") {
		t.Fatal("hovered column has no guide dots")
	}
	for _, size := range [][2]int{{48, 24}, {240, 40}} {
		model.width, model.height = size[0], size[1]
		layout = model.layout()
		result, _ = model.Update(tea.MouseMotionMsg{X: 2, Y: layout.bodyHeight + 6})
		model = result.(Model)
		for _, row := range strings.Split(ansi.Strip(model.View().Content), "\n") {
			if ansi.StringWidth(row) > model.width {
				t.Fatalf("hover tooltip overflowed width %d: %q", model.width, row)
			}
		}
	}
	model.width, model.height = 110, 30
	layout = model.layout()
	chartY = layout.bodyHeight + 6
	result, _ = model.Update(tea.MouseMotionMsg{X: 0, Y: 0})
	model = result.(Model)
	if model.spectrumAnim.hover != -1 {
		t.Fatal("mouse leaving spectrum kept hover highlight")
	}
	hoverView = ansi.Strip(model.View().Content)
	if strings.Contains(strings.Split(hoverView, "\n")[chartY], "·") {
		t.Fatal("hover guide dots remained after mouse left the spectrum")
	}
	result, _ = model.Update(tea.MouseClickMsg{X: 2, Y: chartY, Button: tea.MouseLeft})
	model = result.(Model)
	if model.spectrumAnim.rippleAge != 0 || model.spectrumAnim.rippleCol != 0 || model.spectrumAnim.hover != 0 {
		t.Fatal("clicking spectrum did not start a light ripple")
	}
	before := ansi.Strip(strings.Join(strings.Split(model.View().Content, "\n")[chartY:chartY+layout.spectrumHeight], "\n"))
	result, _ = model.Update(spectrumTickMsg{})
	model = result.(Model)
	after := ansi.Strip(strings.Join(strings.Split(model.View().Content, "\n")[chartY:chartY+layout.spectrumHeight], "\n"))
	if model.spectrumAnim.tick != 1 || before == after {
		t.Fatal("spectrum tick did not animate the ripple")
	}
	model.paused = true
	for range spectrumRippleTicks + 2 {
		result, _ = model.Update(spectrumTickMsg{})
		model = result.(Model)
		if !model.spectrumAnim.ticking {
			break
		}
	}
	if model.spectrumAnim.ticking || model.spectrumAnim.rippleAge != -1 {
		t.Fatal("ripple animation did not stop after expiry")
	}
	result, command = model.Update(tea.MouseClickMsg{X: 2, Y: chartY, Button: tea.MouseLeft})
	model = result.(Model)
	if command == nil || !model.spectrumAnim.ticking || model.spectrumAnim.rippleAge != 0 {
		t.Fatal("paused spectrum click did not restart the animation tick")
	}
	for range spectrumRippleTicks + 2 {
		result, _ = model.Update(spectrumTickMsg{})
		model = result.(Model)
		if !model.spectrumAnim.ticking {
			break
		}
	}
	if model.spectrumAnim.ticking || model.spectrumAnim.rippleAge != -1 {
		t.Fatal("paused ripple did not settle and stop ticking")
	}
}

func TestSpectrumMotionFilterSkipsUnchangedHover(t *testing.T) {
	model := New(nil, nil, false)
	model.width, model.height, model.current = 110, 30, 0
	model.queue = DemoTracks()[:1]
	chartY := model.layout().bodyHeight + 6
	if FilterMouseMotion(model, tea.MouseMotionMsg{X: 2, Y: chartY}) == nil {
		t.Fatal("motion entering spectrum was dropped")
	}
	model.spectrumAnim.hover = 0
	if FilterMouseMotion(model, tea.MouseMotionMsg{X: 2, Y: chartY}) != nil {
		t.Fatal("motion with unchanged hover was not dropped")
	}
	if FilterMouseMotion(model, tea.MouseMotionMsg{X: 0, Y: 0}) == nil {
		t.Fatal("motion leaving spectrum was dropped")
	}
}

func TestSpectrumSmoothsBetweenFrames(t *testing.T) {
	model := New(nil, nil, false)
	model.width, model.height, model.current = 110, 30, 0
	model.queue = DemoTracks()[:1]
	frameMsg := func(level float64) eventMsg {
		frame := player.SpectrumFrame{
			Levels: make([]float64, player.SpectrumBands),
			Peaks:  make([]float64, player.SpectrumBands),
		}
		for index := range frame.Levels {
			frame.Levels[index] = level
			frame.Peaks[index] = level
		}
		data, _ := json.Marshal(frame)
		return eventMsg{event: player.Event{Event: "client-message", Args: []string{"fnmusic-spectrum", string(data)}}, open: true}
	}
	result, _ := model.Update(frameMsg(0.2))
	model = result.(Model)
	result, _ = model.Update(frameMsg(0.8))
	model = result.(Model)
	if model.spectrumAnim.levels[0] != 0.2 {
		t.Fatalf("new frame bypassed animation on first change: %v", model.spectrumAnim.levels[0])
	}
	result, _ = model.Update(spectrumTickMsg{})
	model = result.(Model)
	if level := model.spectrumAnim.levels[0]; level <= 0.2 || level >= 0.8 {
		t.Fatalf("tick did not interpolate level toward target: %v", level)
	}
}
