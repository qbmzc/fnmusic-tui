package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLayoutFitsTerminal(t *testing.T) {
	for _, width := range []int{48, 78, 110} {
		for _, height := range []int{18, 24} {
			m := New(nil, nil, true)
			m.width = width
			m.height = height
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > height {
				t.Errorf("%d cols: %d lines", width, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > width {
					t.Errorf("%d cols overflow: %d %q", width, ansi.StringWidth(line), line)
				}
			}
		}
	}
}
func TestDemoSearchAndPlaybackHonesty(t *testing.T) {
	m := New(nil, nil, true)
	m.input = "北屿"
	m.searching = true
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if len(m.tracks) != 2 || m.searching {
		t.Fatal("demo search did not filter")
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd != nil || m.current != -1 || !strings.Contains(m.status, "真实播放") {
		t.Fatal("demo must not claim real playback")
	}
}
