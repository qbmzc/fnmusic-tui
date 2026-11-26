package ui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/player"
)

func TestLoginMaskedInputAndRetry(t *testing.T) {
	calls := 0
	password := "临时密码 123"
	m := NewLogin("https://nas.example.test", "tester", func(server, user, value string) error {
		calls++
		if server != "https://nas.example.test" || user != "tester" || value != password {
			t.Fatal("login form passed unexpected values")
		}
		if calls == 1 {
			return errors.New("用户名或密码错误")
		}
		return nil
	})
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 32, Height: 13})
	m = updated.(Login)
	for attempt := 0; attempt < 2; attempt++ {
		updated, _ = m.Update(tea.PasteMsg{Content: password})
		m = updated.(Login)
		view := m.View().Content
		if strings.Contains(view, password) || !strings.Contains(view, "•••") {
			t.Fatal("password must be masked")
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 32 {
				t.Fatal("login form overflows narrow terminal")
			}
		}
		updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m = updated.(Login)
		if !m.pending || m.fields[2] != "" || cmd == nil {
			t.Fatal("submit did not clear password")
		}
		updated, _ = m.Update(cmd())
		m = updated.(Login)
		if attempt == 0 && (m.pending || m.Success || !strings.Contains(m.View().Content, "用户名或密码错误")) {
			t.Fatal("login failure should remain visible for retry")
		}
	}
	if !m.Success || calls != 2 {
		t.Fatal("login did not complete")
	}
}

func TestLyricsFollowPlaybackAfterSeek(t *testing.T) {
	lines := parseLyrics("[ar:测试]\n[offset:+100]\n[00:05.50][00:09]第二句\n[00:01.250]第一句\n[00:01.25]翻译\n[00:07] ")
	if len(lines) != 4 || lines[0].ms != 1150 || lines[0].text != "第一句" || len(lines[0].translations) != 1 || lines[0].translations[0] != "翻译" {
		t.Fatalf("unexpected lyrics: %+v", lines)
	}
	for _, tc := range []struct {
		seconds float64
		index   int
	}{{0, -1}, {1.15, 0}, {8, 2}, {9, 3}, {2, 0}} {
		if got := activeLyric(lines, tc.seconds); got != tc.index {
			t.Errorf("at %.2f, got %d; want %d", tc.seconds, got, tc.index)
		}
	}
	plain := parseLyrics("纯文本\n第二行")
	if len(plain) != 2 || activeLyric(plain, 5) != -1 {
		t.Fatal("plain lyrics should remain readable without a timeline")
	}
	words := parseLyrics("[00:12.069]红[00:12.309]尘[00:12.835]多 [00:13.112]<00:13.400>笑[00:13.649]")
	if len(words) != 1 || words[0].ms != 12069 || words[0].text != "红尘多 笑" {
		t.Fatalf("word timestamps should be hidden: %+v", words)
	}
}

func TestPlaylistNavigationPreservesPlayback(t *testing.T) {
	m := New(nil, nil, true)
	m.queue, m.current = DemoTracks(), 0
	for _, key := range []rune{'3', tea.KeyEnter, tea.KeyEscape, '2', 'l'} {
		updated, _ := m.Update(tea.KeyPressMsg{Code: key})
		m = updated.(Model)
		switch key {
		case '3', tea.KeyEscape:
			if m.library != playlists || len(m.playlists) != 1 {
				t.Fatal("expected playlist browser")
			}
		case tea.KeyEnter:
			if m.library != playlistSongs || len(m.tracks) != 4 {
				t.Fatal("expected playlist tracks")
			}
		case '2':
			if m.library != favoriteSongs || len(m.tracks) != 3 {
				t.Fatal("expected favorites")
			}
		case 'l':
			if !m.showLyrics {
				t.Fatal("lyrics page did not open")
			}
		}
		if m.current != 0 || len(m.queue) != 8 {
			t.Fatal("browsing changed the playback queue")
		}
	}
}

func TestResumeCapturesSeekAndClearsAtEnd(t *testing.T) {
	m := New(nil, nil, false)
	m.queue, m.current = DemoTracks()[:1], 0

	for _, position := range []string{"73.5", "25.25"} {
		model, _ := m.Update(eventMsg{event: player.Event{Event: "property-change", Name: "time-pos", Data: json.RawMessage(position)}, open: true})
		m = model.(Model)
	}
	point, changed := m.ResumePoint()
	if !changed || point.Track.GUID != m.queue[0].GUID || point.Seconds != 25.25 {
		t.Fatalf("resume point should follow actual player position: %+v", point)
	}
	restarted := New(nil, nil, false).WithResume(point)
	if !strings.Contains(restarted.View().Content, "c 续播 00:25 晚风经过") {
		t.Fatal("startup should show saved track and time")
	}
	next, cmd := restarted.Update(tea.KeyPressMsg{Code: 'c'})
	if cmd == nil || !next.(Model).busy {
		t.Fatal("c should open the saved track")
	}
	model, _ := m.Update(eventMsg{event: player.Event{Event: "end-file", Reason: "eof"}, open: true})
	point, changed = model.(Model).ResumePoint()
	if !changed || point.Available() {
		t.Fatal("EOF should clear the resume point")
	}
}
