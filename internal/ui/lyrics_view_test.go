package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLyricViewWrapsAndKeepsTranslationBelowCurrentLine(t *testing.T) {
	m := New(nil, nil, false)
	m.queue, m.current = DemoTracks()[:1], 0
	m.showLyrics = true
	m.position = 2
	original := strings.Repeat("远处的灯", 9)
	translation := "The lights beyond the river"
	m.lyrics = parseLyrics("[00:01]上一句\n[00:02]" + original + "\n[00:02]" + translation + "\n[00:03]下一句")

	for _, size := range [][2]int{{48, 18}, {80, 24}, {110, 30}} {
		m.width, m.height = size[0], size[1]
		view := m.View()
		output := ansi.Strip(view.Content)
		var combined string
		foundActive := false
		for _, row := range strings.Split(output, "\n") {
			if ansi.StringWidth(row) > m.width {
				t.Fatalf("%d columns: line overflows: %q", m.width, row)
			}
			if size[0] >= 90 {
				if _, lyric, ok := strings.Cut(row, "│"); ok {
					row = lyric
				}
			}
			if strings.Contains(row, "› 00:02") {
				foundActive = true
			}
			if foundActive {
				combined += row
			}
			if strings.Contains(row, translation) {
				if strings.Contains(row, "› 00:02") {
					t.Fatal("translation must use a separate row")
				}
				break
			}
		}
		combined = strings.ReplaceAll(combined, " ", "")
		if !strings.Contains(combined, original) || !strings.Contains(combined, strings.ReplaceAll(translation, " ", "")) {
			t.Fatalf("%d columns: current lyric or translation incomplete\n%s", m.width, output)
		}
	}
}

func TestDemoLyricPreviewOpensWithKeyboard(t *testing.T) {
	m := New(nil, nil, true)
	result, _ := m.Update(tea.KeyPressMsg{Code: 'l'})
	m = result.(Model)
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "› 01:38") || !strings.Contains(view, "Let the evening breeze pass by") {
		t.Fatal("demo should show a selected bilingual line")
	}
	if m.current != -1 {
		t.Fatal("preview must not change playback state")
	}
}
