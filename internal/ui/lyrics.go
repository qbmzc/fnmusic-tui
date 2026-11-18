package ui

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type lyricLine struct {
	ms           int
	text         string
	translations []string
}

type lyricsMsg struct {
	guid  string
	lines []lyricLine
	err   error
}

var lyricTime = regexp.MustCompile(`^\[([0-9]{1,4}):([0-5][0-9])(?:[.:]([0-9]{1,3}))?\]`)

func parseLyrics(text string) []lyricLine {
	var timed, plain []lyricLine
	offset := 0
	for _, row := range strings.Split(strings.TrimPrefix(text, "\uFEFF"), "\n") {
		row = strings.TrimSpace(row)
		if value, ok := strings.CutPrefix(strings.ToLower(row), "[offset:"); ok {
			offset, _ = strconv.Atoi(strings.TrimSuffix(value, "]"))
			continue
		}
		var times []int
		for {
			match := lyricTime.FindStringSubmatch(row)
			if match == nil {
				break
			}
			minutes, _ := strconv.Atoi(match[1])
			seconds, _ := strconv.Atoi(match[2])
			ms, _ := strconv.Atoi((match[3] + "000")[:3])
			times = append(times, (minutes*60+seconds)*1000+ms)
			row = row[len(match[0]):]
		}
		row = strings.TrimSpace(row)
		for _, ms := range times {
			timed = append(timed, lyricLine{ms: ms, text: row})
		}
		if len(times) == 0 && row != "" && !(strings.HasPrefix(row, "[") && strings.HasSuffix(row, "]")) {
			plain = append(plain, lyricLine{ms: -1, text: row})
		}
	}
	if len(timed) == 0 {
		return plain
	}
	sort.SliceStable(timed, func(i, j int) bool { return timed[i].ms < timed[j].ms })
	lines := make([]lyricLine, 0, len(timed))
	for _, line := range timed {
		line.ms = max(0, line.ms-offset)
		if n := len(lines); n > 0 && lines[n-1].ms == line.ms {
			previous := &lines[n-1]
			if previous.text == "" {
				previous.text = line.text
			} else if line.text != "" && line.text != previous.text {
				previous.translations = append(previous.translations, line.text)
			}
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func activeLyric(lines []lyricLine, position float64) int {
	if len(lines) == 0 || lines[0].ms < 0 {
		return -1
	}
	ms := int(position * 1000)
	return sort.Search(len(lines), func(i int) bool { return lines[i].ms > ms }) - 1
}

func (m Model) loadLyrics(guid string) lyricsMsg {
	text, err := m.api.Lyrics(context.Background(), guid)
	return lyricsMsg{guid, parseLyrics(text), err}
}

var sampleLyrics = parseLyrics(`[00:56]把喧闹留在街角
[00:56]Leave the noise at the corner
[01:21]把心事折成一张船票
[01:21]Fold my thoughts into a ticket
[01:38]让晚风经过耳旁
[01:38]Let the evening breeze pass by
[01:59]听见夜色缓缓流淌
[01:59]Hear the night flow slowly
[02:23]沿着微光走向远方
[02:23]Follow the light into the distance
[02:49]下一站还有新的回响
[02:49]There is another echo at the next stop`)

func (m Model) lyricRows(width, height int) []string {
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#94a3b8"))
	title := "歌词"
	if m.current >= 0 && m.width < 90 {
		title = m.queue[m.current].Title + " · " + m.queue[m.current].Artist()
	}
	rows := []string{lipgloss.NewStyle().Bold(true).Render(cell(title, width)), ""}
	switch {
	case m.current < 0:
		return append(rows, muted.Render(cell("播放歌曲后显示歌词", width)))
	case m.lyricLoading:
		return append(rows, muted.Render(cell("正在加载歌词…", width)))
	case m.lyricErr != nil:
		return append(rows, muted.Render(cell(fmt.Sprintf("歌词加载失败：%v", m.lyricErr), width)))
	case len(m.lyrics) == 0:
		return append(rows, muted.Render(cell("这首歌暂无歌词", width)))
	}

	available := height - len(rows)
	active := activeLyric(m.lyrics, m.position)
	if m.lyrics[0].ms < 0 {
		for _, line := range m.lyrics[m.lyricScroll:] {
			block := lyricBlock(line, width, false)
			rows = append(rows, block[:min(len(block), height-len(rows))]...)
			if len(rows) == height {
				break
			}
		}
		return rows
	}

	anchor := max(0, active)
	focus := lyricBlock(m.lyrics[anchor], width, active >= 0)
	if len(focus) >= available {
		return append(rows, focus[:available]...)
	}

	// Measure terminal rows so wrapped lines and translations stay together.
	var before []string
	for i := anchor - 1; i >= 0; i-- {
		block := lyricBlock(m.lyrics[i], width, false)
		if len(before)+len(block) > (available-len(focus))/2 {
			break
		}
		before = append(block, before...)
	}
	rows = append(rows, before...)
	rows = append(rows, focus...)
	for i := anchor + 1; i < len(m.lyrics); i++ {
		block := lyricBlock(m.lyrics[i], width, false)
		if len(rows)+len(block) > height {
			break
		}
		rows = append(rows, block...)
	}
	return rows
}

func lyricBlock(line lyricLine, width int, active bool) []string {
	rail := "  "
	stamp := ""
	if line.ms >= 0 {
		stamp = clock(float64(line.ms) / 1000)
	}
	stampWidth := 0
	if stamp != "" {
		stampWidth = 7
	}
	lead := rail + cell(stamp, stampWidth)
	indent := strings.Repeat(" ", len(lead))
	textWidth := width - len(lead) - 1

	original := lipgloss.NewStyle().Foreground(lipgloss.Color("#BAC6D6"))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	if active {
		lead = "› " + cell(stamp, stampWidth)
		original = original.Foreground(lipgloss.Color("#FFE9BC")).Background(lipgloss.Color("#3A2D1D")).Bold(true)
		muted = muted.Foreground(lipgloss.Color("#E6CFA5")).Background(lipgloss.Color("#3A2D1D"))
	}
	text := line.text
	if text == "" {
		text = "♪"
	}
	var rows []string
	wrap := func(value string) []string {
		value = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, value)
		return strings.Split(ansi.Wrap(value, textWidth, ""), "\n")
	}
	for i, segment := range wrap(text) {
		prefix := indent
		if i == 0 {
			prefix = lead
		}
		if active {
			rows = append(rows, original.Render(cell(prefix+segment, width)))
		} else {
			rows = append(rows, muted.Render(prefix)+original.Render(cell(segment, width-len(indent))))
		}
	}
	for _, translation := range line.translations {
		for _, segment := range wrap(translation) {
			rows = append(rows, muted.Render(cell(indent+segment, width)))
		}
	}
	return rows
}
