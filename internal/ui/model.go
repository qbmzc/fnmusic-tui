package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"feiniu-tui/internal/feiniu"
	"feiniu-tui/internal/player"
)

type tracksMsg struct {
	page feiniu.Page
	err  error
}
type playedMsg struct {
	index int
	err   error
}
type commandMsg struct{ err error }
type eventMsg struct {
	event player.Event
	open  bool
}

type Model struct {
	api                                *feiniu.Client
	engine                             *player.MPV
	demo                               bool
	tracks                             []feiniu.Track
	total, page, cursor, width, height int
	query, input, status               string
	searching, loading, busy, paused   bool
	queue                              []feiniu.Track
	current, mode                      int
	position, duration, volume         float64
}

func New(api *feiniu.Client, engine *player.MPV, demo bool) Model {
	m := Model{api: api, engine: engine, demo: demo, page: 1, current: -1, width: 100, height: 30, volume: 70, status: "正在加载曲库…", loading: !demo}
	if demo {
		m.tracks = DemoTracks()
		m.total = len(m.tracks)
		m.status = "演示模式 · 无音频输出"
	}
	return m
}
func (m Model) Init() tea.Cmd {
	if m.demo {
		return nil
	}
	return tea.Batch(m.fetch(), m.waitEvent(), m.command("set_property", "volume", 70))
}
func (m Model) fetch() tea.Cmd {
	return func() tea.Msg {
		p, err := m.api.Tracks(context.Background(), m.query, m.page, 50)
		return tracksMsg{p, err}
	}
}
func (m Model) waitEvent() tea.Cmd {
	return func() tea.Msg { e, ok := <-m.engine.Events; return eventMsg{e, ok} }
}
func (m Model) command(args ...any) tea.Cmd {
	if m.demo {
		return nil
	}
	return func() tea.Msg { return commandMsg{m.engine.Command(args...)} }
}
func (m *Model) play(index int) tea.Cmd {
	if m.demo {
		m.status = "演示模式 · 真实播放请先 login"
		return nil
	}
	if m.busy || index < 0 || index >= len(m.queue) {
		return nil
	}
	m.busy = true
	m.status = "正在打开音频…"
	track := m.queue[index]
	return func() tea.Msg {
		address, headers, err := m.api.Stream(context.Background(), track.GUID)
		if err == nil {
			err = m.engine.Play(address, headers)
		}
		return playedMsg{index, err}
	}
}
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tracksMsg:
		m.loading = false
		if msg.err != nil {
			m.status = msg.err.Error()
			break
		}
		m.tracks = msg.page.List
		m.total = int(msg.page.Total)
		m.cursor = 0
		m.status = "曲库已就绪"
	case playedMsg:
		m.busy = false
		if msg.err != nil {
			m.status = msg.err.Error()
			break
		}
		m.current = msg.index
		m.position = 0
		m.duration = float64(m.queue[m.current].Duration) / 1000
		m.paused = false
		m.status = "正在播放"
		return m, m.command("set_property", "pause", false)
	case commandMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
	case eventMsg:
		if !msg.open {
			m.status = "mpv 已退出，请退出程序后重试"
			return m, nil
		}
		e := msg.event
		if e.Event == "property-change" && string(e.Data) != "null" {
			switch e.Name {
			case "time-pos":
				_ = json.Unmarshal(e.Data, &m.position)
			case "duration":
				_ = json.Unmarshal(e.Data, &m.duration)
			case "pause":
				_ = json.Unmarshal(e.Data, &m.paused)
			case "volume":
				_ = json.Unmarshal(e.Data, &m.volume)
			}
		}
		if e.Event == "end-file" {
			if e.Reason == "eof" && m.current >= 0 && !m.busy {
				next := m.current + 1
				if m.mode == 1 {
					next = m.current
				}
				if m.mode == 2 {
					next = rand.IntN(len(m.queue))
				}
				if next >= len(m.queue) {
					m.status = "当前队列已播放完毕"
				} else {
					return m, tea.Batch(m.play(next), m.waitEvent())
				}
			}
			if e.Reason == "error" {
				m.status = "音频播放失败: " + e.Error
			}
		}
		return m, m.waitEvent()
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.searching {
			return m.searchKey(msg)
		}
		switch key {
		case "q":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.tracks)-1 {
				m.cursor++
			}
		case "enter":
			if len(m.tracks) > 0 && !m.busy && !m.loading {
				m.queue = append([]feiniu.Track(nil), m.tracks...)
				return m, m.play(m.cursor)
			}
		case "space":
			return m, m.command("cycle", "pause")
		case "n":
			return m, m.play(m.current + 1)
		case "p":
			return m, m.play(m.current - 1)
		case "left":
			return m, m.command("seek", -5, "relative")
		case "right":
			return m, m.command("seek", 5, "relative")
		case "+", "=":
			return m, m.command("set_property", "volume", min(100, m.volume+5))
		case "-":
			return m, m.command("set_property", "volume", max(0, m.volume-5))
		case "r":
			m.mode = (m.mode + 1) % 3
		case "/":
			if !m.loading {
				m.searching = true
				m.input = m.query
				m.status = "输入关键词，Enter 搜索，Esc 取消"
			}
		case "esc":
			if !m.loading {
				m.query = ""
				m.page = 1
				return m, m.load()
			}
		case "]", "pgdown":
			if !m.loading && m.page*50 < m.total {
				m.page++
				return m, m.load()
			}
		case "[", "pgup":
			if !m.loading && m.page > 1 {
				m.page--
				return m, m.load()
			}
		}
	}
	return m, nil
}
func (m Model) searchKey(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		m.searching = false
		m.status = "已取消搜索"
	case "enter":
		m.searching = false
		m.query = strings.TrimSpace(m.input)
		m.page = 1
		return m, m.load()
	case "backspace":
		r := []rune(m.input)
		if len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	default:
		if key.Text != "" {
			m.input += key.Text
		}
	}
	return m, nil
}
func (m *Model) load() tea.Cmd {
	if m.demo {
		m.tracks = nil
		for _, t := range DemoTracks() {
			if strings.Contains(strings.ToLower(t.Title+" "+t.Artist()), strings.ToLower(m.query)) {
				m.tracks = append(m.tracks, t)
			}
		}
		m.total = len(m.tracks)
		m.cursor = 0
		m.status = "演示曲库 · 无音频输出"
		return nil
	}
	m.loading = true
	m.status = "正在加载…"
	return m.fetch()
}

func cell(s string, width int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = ansi.Truncate(s, width, "…")
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
func clock(s float64) string { return fmt.Sprintf("%02d:%02d", int(s)/60, int(s)%60) }

func (m Model) View() tea.View {
	w, h := m.width, m.height
	if w < 48 || h < 18 {
		return tea.NewView("终端窗口过小，请调整到至少 48 列 × 18 行。\nq / Ctrl+C 退出")
	}
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color("#80d7bd"))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#94a3b8"))
	selected := lipgloss.NewStyle().Foreground(lipgloss.Color("#b5f3df")).Background(lipgloss.Color("#203c38"))
	line := muted.Render(strings.Repeat("─", w))
	head := "▥ feiniu / tui"
	if m.demo {
		head += "  [DEMO]"
	}
	header := accent.Render(cell(head, w-14)) + muted.Render("曲库浏览      ")
	title := "所有歌曲"
	if m.query != "" {
		title = "搜索: " + m.query
	}
	search := "/ 搜索歌曲、歌手    [ ] 翻页"
	if m.searching {
		search = "/ " + m.input + "▏"
	}
	bodyHeight := h - 12
	sideWidth, rightWidth := 0, 0
	if w >= 105 {
		sideWidth = 17
		rightWidth = 27
	} else if w >= 78 {
		sideWidth = 17
	}
	mainWidth := w - sideWidth - rightWidth
	listWidth := mainWidth - 2
	displayRows := max(1, bodyHeight-4)
	start := 0
	if m.cursor >= displayRows {
		start = m.cursor - displayRows + 1
	}
	rows := []string{accent.Render(cell(title+fmt.Sprintf(" / %d", m.total), listWidth)), muted.Render(cell(search, listWidth)), muted.Render(cell("#   歌曲 / 歌手", listWidth-6) + " 时长 ")}
	for i := start; i < len(m.tracks) && i < start+displayRows; i++ {
		t := m.tracks[i]
		pointer := " "
		if len(m.queue) > 0 && m.current >= 0 && t.GUID == m.queue[m.current].GUID {
			pointer = ">"
		}
		text := fmt.Sprintf("%s%02d ", pointer, i+1) + cell(t.Title+" · "+t.Artist(), listWidth-11) + " " + clock(float64(t.Duration)/1000)
		if i == m.cursor {
			rows = append(rows, selected.Render(cell(text, listWidth)))
		} else {
			rows = append(rows, cell(text, listWidth))
		}
	}
	if len(m.tracks) == 0 {
		rows = append(rows, muted.Render(cell("没有歌曲", listWidth)))
	}
	for len(rows) < bodyHeight-1 {
		rows = append(rows, strings.Repeat(" ", listWidth))
	}
	rows = append(rows, muted.Render(cell(fmt.Sprintf("第 %d 页 · 当前页 %d 首", m.page, len(m.tracks)), listWidth)))
	main := lipgloss.NewStyle().Width(mainWidth).Padding(0, 1).Render(strings.Join(rows, "\n"))
	panels := []string{}
	if sideWidth > 0 {
		nav := []string{"音乐库", "", "> 所有歌曲", "  / 搜索", "", "播放", "  n 下一首", "  p 上一首", "  r 播放模式", "", "当前页队列"}
		nav = nav[:min(len(nav), bodyHeight)]
		for len(nav) < bodyHeight {
			nav = append(nav, "")
		}
		for i := range nav {
			nav[i] = muted.Render(cell(nav[i], sideWidth-2)) + muted.Render("│ ")
		}
		panels = append(panels, strings.Join(nav, "\n"))
	}
	panels = append(panels, main)
	current := "尚未播放"
	if m.current >= 0 {
		current = m.queue[m.current].Title + " · " + m.queue[m.current].Artist()
	}
	if rightWidth > 0 {
		now := []string{"正在播放", "", current}
		if m.current >= 0 {
			now = append(now, "", m.queue[m.current].Album.Name, m.queue[m.current].Spec(), "", "接下来")
			for i := m.current + 1; i < len(m.queue) && i < m.current+5; i++ {
				now = append(now, m.queue[i].Title)
			}
		} else {
			now = append(now, "", "选择歌曲后按 Enter", "", "播放声音输出到本机")
		}
		now = now[:min(len(now), bodyHeight)]
		for len(now) < bodyHeight {
			now = append(now, "")
		}
		for i := range now {
			now[i] = muted.Render("│ ") + cell(now[i], rightWidth-2)
		}
		panels = append(panels, strings.Join(now, "\n"))
	}
	playState := "▶"
	if m.paused {
		playState = "Ⅱ"
	}
	mode := []string{"顺序播放", "单曲循环", "随机播放"}[m.mode]
	info := cell(playState+" "+current, w-25) + muted.Render(cell(mode+fmt.Sprintf(" VOL %.0f%%", m.volume), 25))
	barWidth := w - 14
	filled := 0
	if m.duration > 0 {
		filled = min(barWidth, int(float64(barWidth)*m.position/m.duration))
	}
	progress := clock(m.position) + " " + accent.Render(strings.Repeat("━", max(0, filled))) + muted.Render(strings.Repeat("─", max(0, barWidth-filled))) + " " + clock(m.duration)
	help := "↑↓/jk 选择  Enter 播放  Space 暂停  / 搜索  q 退出"
	content := strings.Join([]string{header, line, lipgloss.JoinHorizontal(lipgloss.Top, panels...), line, info, progress, line, muted.Render(cell(help, w)), accent.Render(cell(m.status, w))}, "\n")
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "FeiNiu TUI"
	return v
}

func DemoTracks() []feiniu.Track {
	names := [][4]string{{"晚风经过", "北屿", "夜航日记", "272000"}, {"海岸线", "留声计划", "蓝色时刻", "228000"}, {"雨后散步", "林间来信", "四季慢行", "246000"}, {"凌晨两点", "陈未", "城市切片", "312000"}, {"留一盏灯", "北屿", "夜航日记", "236000"}, {"山间来信", "南方邮差", "未寄出的信", "260000"}, {"无人车站", "迟到的夏天", "回程", "217000"}, {"银河漫游", "Signal Park", "Orbit", "378000"}}
	tracks := make([]feiniu.Track, len(names))
	for i, n := range names {
		tracks[i] = feiniu.Track{GUID: fmt.Sprint(i), Title: n[0], Album: feiniu.Named{Name: n[2]}, Artists: []feiniu.Named{{Name: n[1]}}}
		_ = tracks[i].Duration.UnmarshalJSON([]byte(n[3]))
	}
	return tracks
}
