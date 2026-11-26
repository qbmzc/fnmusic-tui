package ui

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/player"
)

func TestParseWordLyrics(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		words []lyricWord
	}{
		{"square timestamps", "[00:01]想[00:01.250]把[00:02]梦[00:03]", []lyricWord{{1000, "想"}, {1250, "把"}, {2000, "梦"}}},
		{"angle timestamps", "[00:01]<00:01.250>想<00:02>把<00:03>梦", []lyricWord{{1250, "想"}, {2000, "把"}, {3000, "梦"}}},
		{"offset", "[offset:100]\n[00:01]想[00:01.250]把[00:02]梦", []lyricWord{{900, "想"}, {1150, "把"}, {1900, "梦"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			lines := parseLyrics(test.input)
			if len(lines) != 1 || lines[0].text != "想把梦" || !reflect.DeepEqual(lines[0].words, test.words) {
				t.Fatalf("unexpected word lyrics: %+v", lines)
			}
		})
	}
	lines := parseLyrics("[00:01][00:10]想[00:02]把梦\n[00:01]Want to dream")
	if len(lines) != 2 || lines[1].words[1].ms != 11000 || len(lines[0].translations) != 1 {
		t.Fatalf("repeated lyrics or translation lost: %+v", lines)
	}
}

func TestWordLyricsFollowPlayerPosition(t *testing.T) {
	model := New(nil, nil, false)
	model.queue, model.current = DemoTracks()[:1], 0
	model.showLyrics = true
	model.lyrics = parseLyrics("[00:01]想[00:02]把[00:03]梦[00:04]\n[00:01]Want to dream\n[00:05]下一句")
	sung := lipgloss.NewStyle().Foreground(lipgloss.Color("#80D7EB")).Bold(true)
	pending := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	for _, test := range []struct {
		position  float64
		highlight int
	}{{1, 1}, {1.999, 1}, {2, 2}, {3.5, 3}, {1.5, 1}} {
		result, _ := model.Update(eventMsg{event: player.Event{Event: "property-change", Name: "time-pos", Data: json.RawMessage(fmt.Sprint(test.position))}, open: true})
		model = result.(Model)
		output := strings.Join(model.lyricRows(40, 12), "\n")
		for index, word := range []string{"想", "把", "梦"} {
			style := pending
			if index < test.highlight {
				style = sung
			}
			if !strings.Contains(output, style.Render(word)) {
				t.Fatalf("at %.3f: unexpected highlight for %s: %q", test.position, word, output)
			}
		}
		if !strings.Contains(output, pending.Render(strings.Repeat(" ", 9)+"Want to dream"+strings.Repeat(" ", 18))) {
			t.Fatal("translation must remain muted on its own row")
		}
	}
}

func TestWordLyricsWrapWithoutLosingTextOrHighlight(t *testing.T) {
	line := parseLyrics("[00:01]想[00:02]把[00:03]前[00:04]世[00:05]谜[00:06]语[00:07]都[00:08]破[00:09]解")[0]
	rows := lyricBlock(line, 20, true, 6)
	var text strings.Builder
	for index, row := range rows {
		if ansi.StringWidth(row) != 20 {
			t.Fatalf("row width changed: %q", row)
		}
		plain := ansi.Strip(row)
		if index == 0 {
			plain = strings.TrimPrefix(plain, "› 00:01  ")
		}
		text.WriteString(strings.TrimSpace(plain))
	}
	if text.String() != "想把前世谜语都破解" {
		t.Fatalf("wrapped text lost: %q", text.String())
	}
	sung := lipgloss.NewStyle().Foreground(lipgloss.Color("#80D7EB")).Bold(true)
	pending := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	if len(rows) < 2 || !strings.Contains(rows[1], sung.Render("语")) || !strings.Contains(rows[1], pending.Render("都")) {
		t.Fatalf("wrapped row lost word colors: %q", rows)
	}
}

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
