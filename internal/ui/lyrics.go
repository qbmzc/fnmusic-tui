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
	words        []lyricWord
	translations []string
}

type lyricWord struct {
	ms   int
	text string
}

type lyricsMsg struct {
	guid  string
	lines []lyricLine
	err   error
}

var lyricTime = regexp.MustCompile(`^\[([0-9]{1,4}):([0-5][0-9])(?:[.:]([0-9]{1,3}))?\]`)

var wordTime = regexp.MustCompile(`\[[0-9]{1,4}:[0-5][0-9](?:[.:][0-9]{1,3})?\]|<[0-9]{1,4}:[0-5][0-9](?:[.:][0-9]{1,3})?>`)

func lyricMillis(stamp string) int {
	parts := strings.Split(strings.ReplaceAll(strings.Trim(stamp, "[]<>"), ".", ":"), ":")
	minutes, _ := strconv.Atoi(parts[0])
	seconds, _ := strconv.Atoi(parts[1])
	fraction := ""
	if len(parts) == 3 {
		fraction = parts[2]
	}
	ms, _ := strconv.Atoi((fraction + "000")[:3])
	return (minutes*60+seconds)*1000 + ms
}

func parseLyricWords(row string, start int) (string, []lyricWord) {
	matches := wordTime.FindAllStringIndex(row, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(row), nil
	}
	var text strings.Builder
	var words []lyricWord
	previous := 0
	for _, match := range matches {
		if segment := row[previous:match[0]]; segment != "" {
			text.WriteString(segment)
			words = append(words, lyricWord{ms: start, text: segment})
		}
		start = lyricMillis(row[match[0]:match[1]])
		previous = match[1]
	}
	if segment := row[previous:]; segment != "" {
		text.WriteString(segment)
		words = append(words, lyricWord{ms: start, text: segment})
	}
	return text.String(), words
}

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
			times = append(times, lyricMillis(match[0]))
			row = row[len(match[0]):]
		}
		row = strings.TrimSpace(row)
		var words []lyricWord
		if len(times) > 0 {
			row, words = parseLyricWords(row, times[0])
		}
		for _, ms := range times {
			line := lyricLine{ms: ms, text: row}
			for _, word := range words {
				line.words = append(line.words, lyricWord{ms: word.ms + ms - times[0], text: word.text})
			}
			timed = append(timed, line)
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
		for index := range line.words {
			line.words[index].ms = max(0, line.words[index].ms-offset)
		}
		if n := len(lines); n > 0 && lines[n-1].ms == line.ms {
			previous := &lines[n-1]
			if previous.text == "" {
				previous.text = line.text
				previous.words = line.words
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
[01:38]让[01:39]晚[01:40]风[01:41]经[01:43]过[01:44]耳[01:45]旁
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

	active := activeLyric(m.lyrics, m.position)
	for _, index := range m.lyricWindow(width, height) {
		block := lyricBlock(m.lyrics[index], width, index == active, m.position)
		rows = append(rows, block[:min(len(block), height-len(rows))]...)
	}
	return rows
}

func (m Model) lyricWindow(width, height int) []int {
	available := height - 2
	var indices []int
	if m.lyrics[0].ms < 0 {
		for index := m.lyricScroll; index < len(m.lyrics); index++ {
			indices = append(indices, index)
			available -= len(lyricBlock(m.lyrics[index], width, false, m.position))
			if available <= 0 {
				break
			}
		}
		return indices
	}

	active := activeLyric(m.lyrics, m.position)
	anchor := max(0, active)
	focus := lyricBlock(m.lyrics[anchor], width, active >= 0, m.position)
	indices = append(indices, anchor)
	if len(focus) >= available {
		return indices
	}

	// Measure terminal rows so wrapped lines and translations stay together.
	before := 0
	for i := anchor - 1; i >= 0; i-- {
		block := lyricBlock(m.lyrics[i], width, false, m.position)
		if before+len(block) > (available-len(focus))/2 {
			break
		}
		before += len(block)
		indices = append([]int{i}, indices...)
	}
	available -= before + len(focus)
	for i := anchor + 1; i < len(m.lyrics); i++ {
		block := lyricBlock(m.lyrics[i], width, false, m.position)
		if len(block) > available {
			break
		}
		available -= len(block)
		indices = append(indices, i)
	}
	return indices
}

func lyricBlock(line lyricLine, width int, active bool, position float64) []string {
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
		original = original.Foreground(lipgloss.Color("#80D7EB")).Bold(true)
	}
	text := line.text
	if text == "" {
		text = "♪"
	}
	var rows []string
	clean := func(value string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, value)
	}
	text = clean(text)
	if active && len(line.words) > 0 {
		var styled strings.Builder
		for _, word := range line.words {
			style := muted
			if word.ms <= int(position*1000) {
				style = original
			}
			styled.WriteString(style.Render(clean(word.text)))
		}
		text = styled.String()
	} else {
		text = original.Render(text)
	}
	for i, segment := range strings.Split(ansi.Wrap(text, textWidth, ""), "\n") {
		prefix := indent
		if i == 0 {
			prefix = lead
		}
		rows = append(rows, muted.Render(prefix)+segment+strings.Repeat(" ", max(0, width-ansi.StringWidth(prefix+segment))))
	}
	for _, translation := range line.translations {
		for _, segment := range strings.Split(ansi.Wrap(clean(translation), textWidth, ""), "\n") {
			rows = append(rows, muted.Render(cell(indent+segment, width)))
		}
	}
	return rows
}
