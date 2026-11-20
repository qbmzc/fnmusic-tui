package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpLineCountMatchesRenderedContent(t *testing.T) {
	noop := func(s ...string) string { return strings.Join(s, "") }
	for _, width := range []int{46, 75, 76, 78, 108} {
		got := len(helpContent(width, noop, noop))
		want := helpLineCount(width)
		if got != want {
			t.Errorf("width %d: helpContent produced %d lines, helpLineCount returned %d", width, got, want)
		}
	}
}

func TestHelpAndHintsFitAllTerminalSizes(t *testing.T) {
	widths := []int{48, 54, 62, 76, 78, 80, 84, 110}
	heights := []int{18, 24, 30}

	for _, width := range widths {
		for _, height := range heights {
			cases := []struct {
				name       string
				setup      func(*Model)
				wantSubstr []string
			}{
				{
					name:       "library",
					setup:      func(m *Model) {},
					wantSubstr: []string{"+/- 音量", "? 快捷键"},
				},
				{
					name: "timed-lyrics",
					setup: func(m *Model) {
						m.showLyrics = true
					},
					wantSubstr: []string{"+/- 音量", "? 快捷键"},
				},
				{
					name: "plain-lyrics",
					setup: func(m *Model) {
						m.demo = false
						m.queue, m.current = DemoTracks()[:1], 0
						m.lyrics = parseLyrics("第一行纯文本歌词\n第二行纯文本歌词")
						m.showLyrics = true
					},
					wantSubstr: []string{"+/- 音量", "? 快捷键"},
				},
				{
					name: "help",
					setup: func(m *Model) {
						m.showHelp = true
					},
					wantSubstr: []string{"快捷键帮助", "快捷键说明", "?/Esc 返回"},
				},
			}

			for _, tc := range cases {
				m := New(nil, nil, true)
				m.width, m.height = width, height
				tc.setup(&m)
				output := ansi.Strip(m.View().Content)
				lines := strings.Split(output, "\n")
				if len(lines) > height {
					t.Errorf("%s %dx%d: %d lines exceed height", tc.name, width, height, len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > width {
						t.Errorf("%s %dx%d: line width %d overflows: %q", tc.name, width, height, ansi.StringWidth(line), line)
					}
				}
				for _, sub := range tc.wantSubstr {
					if !strings.Contains(output, sub) {
						t.Errorf("%s %dx%d: missing %q\n%s", tc.name, width, height, sub, output)
					}
				}
			}
		}
	}
}

func TestHelpPageShowsAllShortcutsOnStandardTerminal(t *testing.T) {
	m := New(nil, nil, true)
	m.width, m.height = 80, 24

	updated, _ := m.Update(tea.KeyPressMsg{Code: '?'})
	m = updated.(Model)
	if !m.showHelp {
		t.Fatal("? should open help page")
	}
	if m.helpMaxScroll() != 0 {
		t.Fatalf("expected 80x24 help page to fit without scrolling, got maxScroll=%d", m.helpMaxScroll())
	}

	view := ansi.Strip(m.View().Content)
	for _, group := range shortcutGroups {
		if !strings.Contains(view, group.title) {
			t.Errorf("missing group %q", group.title)
		}
		for _, item := range group.items {
			if !strings.Contains(view, item.key) || !strings.Contains(view, item.desc) {
				t.Errorf("missing shortcut %q / %q\n%s", item.key, item.desc, view)
			}
		}
	}
}

func TestHelpPageNavigationAndIsolation(t *testing.T) {
	m := New(nil, nil, true)
	m.width, m.height = 48, 18
	m.showLyrics = true

	// Open help from lyrics view.
	updated, _ := m.Update(tea.KeyPressMsg{Code: '?'})
	m = updated.(Model)
	if !m.showHelp || !m.showLyrics {
		t.Fatal("opening help from lyrics should preserve lyrics state")
	}

	// Narrow terminal requires scrolling.
	maxScroll := m.helpMaxScroll()
	if maxScroll == 0 {
		t.Fatal("expected narrow 48x18 help page to require scrolling")
	}
	for i := 0; i < maxScroll+5; i++ {
		updated, _ = m.Update(tea.KeyPressMsg{Code: 'j'})
		m = updated.(Model)
	}
	if m.helpScroll != maxScroll {
		t.Fatalf("helpScroll = %d, want clamped at %d", m.helpScroll, maxScroll)
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "q / Ctrl+C") {
		t.Fatal("scrolling to bottom should reveal final shortcut")
	}

	// Page up scrolls back up.
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	m = updated.(Model)
	if m.helpScroll >= maxScroll {
		t.Fatal("PgUp should scroll help page up")
	}

	// Library keys should be ignored while help is open, while playback mode toggle still works.
	for _, code := range []rune{'2', '/', 'l', 'f', tea.KeyEnter} {
		updated, _ = m.Update(tea.KeyPressMsg{Code: code})
		m = updated.(Model)
	}
	if m.library != allSongs || m.searching || !m.showLyrics || !m.showHelp {
		t.Fatal("library navigation keys should not mutate state while help is open")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: 'r'})
	m = updated.(Model)
	if m.mode != 1 {
		t.Fatal("playback control key r should still work while help is open")
	}

	// Resizing to wide terminal clamps scroll to 0.
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)
	if m.helpScroll != 0 {
		t.Fatalf("resizing to wide terminal should clamp helpScroll to 0, got %d", m.helpScroll)
	}

	// Esc closes help and returns to lyrics view.
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.showHelp || !m.showLyrics {
		t.Fatal("Esc should close help page and return to lyrics view")
	}
}
