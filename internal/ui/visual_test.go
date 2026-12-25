package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/config"
)

func TestVisualModeCycle(t *testing.T) {
	m := New(nil, nil, false)
	if m.VisualMode() != config.Snow {
		t.Fatal("expected snow by default")
	}
	for _, want := range []config.VisualMode{config.Off, config.Snow} {
		next, cmd := m.Update(tea.KeyPressMsg{Code: 'V'})
		m = next.(Model)
		if m.VisualMode() != want || (cmd != nil) != (want == config.Snow) {
			t.Fatalf("V did not activate mode %v", want)
		}
		next, tick := m.Update(snowTickMsg{})
		m = next.(Model)
		if (tick != nil) != (want == config.Snow) {
			t.Fatalf("unexpected snow timer for %v", want)
		}
	}
}

func TestSnowPreservesTextAndLayout(t *testing.T) {
	m := New(nil, nil, true)
	for _, size := range [][2]int{{48, 18}, {110, 30}, {180, 49}} {
		m.width, m.height = size[0], size[1]
		plain := m.WithVisualMode(config.Off).View().Content
		initial := m.View().Content
		if initial == plain {
			t.Fatal("snow missing")
		}
		for range 12 {
			next, _ := m.Update(snowTickMsg{})
			m = next.(Model)
			view := m.View().Content
			if ansi.StringWidth(view) != ansi.StringWidth(plain) || strings.NewReplacer("❄", " ", "*", " ", "·", " ").Replace(view) != strings.ReplaceAll(plain, "·", " ") {
				t.Fatal("snow changed text or dimensions")
			}
		}
		if m.View().Content == initial {
			t.Fatal("snow did not move")
		}
	}
}

func TestQuickSnowToggleKeepsOneTimer(t *testing.T) {
	m := New(nil, nil, true)
	for _, want := range []config.VisualMode{config.Off, config.Snow} {
		next, cmd := m.nextVisualMode()
		m = next.(Model)
		if m.VisualMode() != want || cmd != nil {
			t.Fatalf("toggle to %v started a second timer", want)
		}
	}
	if _, tick := m.Update(snowTickMsg{}); tick == nil {
		t.Fatal("pending tick did not continue the snowfall")
	}
}
