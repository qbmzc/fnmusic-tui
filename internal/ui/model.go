package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/config"
	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

type tracksMsg struct {
	tracks    []feiniu.Track
	playlists []feiniu.Playlist
	total     int
	err       error
}
type playedMsg struct {
	index int
	queue []feiniu.Track
	page  playbackPage
	err   error
}
type commandMsg struct{ err error }
type historyMsg struct{ err error }
type eventMsg struct {
	event player.Event
	open  bool
}

type Model struct {
	api                                      *feiniu.Client
	engine                                   *player.MPV
	demo                                     bool
	tracks                                   []feiniu.Track
	library                                  libraryView
	playlist                                 feiniu.Playlist
	playlists                                []feiniu.Playlist
	showLyrics, lyricLoading, savingFavorite bool
	showHelp                                 bool
	lyrics                                   []lyricLine
	lyricErr                                 error
	lyricScroll, helpScroll                  int
	libraryScroll                            int
	lastClick                                tea.Mouse
	lastClickAt                              time.Time
	total, page, cursor, width, height       int
	query, input, status                     string
	searching, loading, busy, paused         bool
	queue                                    []feiniu.Track
	queuePage                                playbackPage
	current, mode                            int
	position, duration, volume               float64
	recordPlayback                           bool
	resume                                   config.ResumePoint
	resumeChanged                            bool
	buildLabel, version, updateNotice        string
	spectrum                                 player.SpectrumFrame
	spectrumAnim                             spectrumAnim
	spectrumHidden                           bool
}

func New(api *feiniu.Client, engine *player.MPV, demo bool) Model {
	m := Model{api: api, engine: engine, demo: demo, page: 1, current: -1, width: 100, height: 30, volume: 70, status: "正在加载曲库…", loading: !demo}
	m.spectrumAnim.hover, m.spectrumAnim.rippleAge = -1, -1
	if demo {
		m.tracks = DemoTracks()
		m.total = len(m.tracks)
		m.status = "演示模式 · 无音频输出"
	}
	return m
}
func (m Model) WithResume(point config.ResumePoint) Model {
	m.resume = point
	return m
}

func (m Model) ResumePoint() (config.ResumePoint, bool) {
	return m.resume, m.resumeChanged
}

func (m Model) WithPlaybackMode(mode int) Model {
	m.mode = mode
	return m
}

func (m Model) PlaybackMode() int { return m.mode }

func (m Model) Init() tea.Cmd {
	if m.demo {
		return nil
	}
	return tea.Batch(m.fetch(), m.waitEvent(), m.command("set_property", "volume", 70), m.checkUpdate())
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
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case updateMsg:
		if msg.err != nil {
			m.updateNotice = "更新检查失败，按 U 重试"
		} else if msg.release != nil {
			m.updateNotice = "新版 " + msg.release.Version + "：退出后运行 fnmusic-tui update"
		} else {
			m.updateNotice = ""
		}
	case tea.WindowSizeMsg:
		m.lastClickAt = time.Time{}
		m.spectrumAnim.hover = -1
		m.width = msg.Width
		m.height = msg.Height
		if m.showHelp {
			m.helpScroll = min(m.helpScroll, m.helpMaxScroll())
		}
	case tracksMsg:
		m.loading = false
		if msg.err != nil {
			m.status = msg.err.Error()
			break
		}
		m.tracks, m.playlists, m.total = msg.tracks, msg.playlists, msg.total
		m.cursor = 0
		if m.page == m.queuePage.number {
			m.followPlayback()
		}
		m.status = "曲库已就绪"
	case favoriteMsg:
		cmd := m.applyFavorite(msg)
		return m, cmd
	case lyricsMsg:
		if m.current >= 0 && msg.guid == m.queue[m.current].GUID {
			m.lyrics, m.lyricErr, m.lyricLoading = msg.lines, msg.err, false
		}
	case coverMsg:
		if msg.err == nil && !m.busy && m.current >= 0 && msg.guid == m.queue[m.current].GUID {
			return m, func() tea.Msg { return commandMsg{m.engine.SetCover(msg.data)} }
		}
	case playedMsg:
		m.busy = false
		if msg.err != nil {
			m.status = msg.err.Error()
			break
		}
		m.current, m.queue, m.queuePage = msg.index, msg.queue, msg.page
		m.followPlayback()
		m.position = 0
		m.recordPlayback = true
		m.duration = float64(m.queue[m.current].Duration) / 1000
		m.paused = false
		m.status = "正在播放"
		m.lyrics, m.lyricErr, m.lyricLoading, m.lyricScroll = nil, nil, true, 0
		guid := m.queue[m.current].GUID
		return m, tea.Batch(m.command("set_property", "pause", false), func() tea.Msg { return m.loadLyrics(guid) }, m.loadCover(m.queue[m.current]))
	case historyMsg:
		if msg.err != nil {
			m.status = "播放记录未保存：" + msg.err.Error()
		}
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
		if e.Event == "client-message" && len(e.Args) == 1 && e.Args[0] == "fnmusic-output-disconnected" {
			m.paused = true
			m.status = "耳机或外部音频输出已断开，已暂停；按 Space 继续"
			return m, m.waitEvent()
		}
		if levels, ok := e.Spectrum(); ok {
			m.spectrum = levels
			if cmd := m.receiveSpectrum(); cmd != nil {
				return m, tea.Batch(m.waitEvent(), cmd)
			}
			return m, m.waitEvent()
		}
		if offset := e.MediaSkip(); offset != 0 {
			cmd := m.skip(offset)
			return m, tea.Batch(cmd, m.waitEvent())
		}
		if e.Event == "property-change" && string(e.Data) != "null" {
			switch e.Name {
			case "time-pos":
				if err := json.Unmarshal(e.Data, &m.position); err == nil && m.current >= 0 && !m.busy {
					track := m.queue[m.current]
					if m.position > 0 || m.resume.Track.GUID == track.GUID {
						source := m.queuePage.source
						m.resume = config.ResumePoint{
							Track: track, Seconds: m.position, Queue: m.queue,
							Source: config.ResumeSource{Library: uint8(source.view), Query: source.query, PlaylistGUID: source.playlistGUID, Page: m.queuePage.number, Total: m.queuePage.total},
						}
						m.resumeChanged = true
					}
					if m.position > 0 && m.recordPlayback && !m.paused {
						m.recordPlayback = false
						at := time.Now()
						report := func() tea.Msg { return historyMsg{m.api.ReportPlayback(context.Background(), track.GUID, at)} }
						return m, tea.Batch(report, m.waitEvent())
					}
				}
			case "duration":
				_ = json.Unmarshal(e.Data, &m.duration)
			case "pause":
				_ = json.Unmarshal(e.Data, &m.paused)
			case "volume":
				_ = json.Unmarshal(e.Data, &m.volume)
			}
		}
		if e.Event == "end-file" {
			m.recordPlayback = false
			if e.Reason == "eof" && m.current >= 0 && !m.busy {
				if m.resume.Track.GUID == m.queue[m.current].GUID {
					m.resume, m.resumeChanged = config.ResumePoint{}, true
				}
				next := m.current + 1
				if m.mode == 1 {
					next = m.current
				}
				if cmd := m.advancePlayback(next); cmd != nil {
					return m, tea.Batch(cmd, m.waitEvent())
				}
				m.status = "当前队列已播放完毕"
			}
			if e.Reason == "error" {
				m.status = "音频播放失败: " + e.Error
			}
		}
		return m, m.waitEvent()
	case tea.PasteMsg:
		if m.searching {
			m.input += strings.Join(strings.Fields(msg.Content), " ")
		}
	case tea.MouseClickMsg:
		return m.mouseClick(msg.Mouse())
	case tea.MouseMotionMsg:
		return m.mouseMotion(msg.Mouse())
	case tea.MouseWheelMsg:
		return m.mouseWheel(msg.Mouse())
	case spectrumTickMsg:
		if m.advanceSpectrum() {
			return m, spectrumTick()
		}
		m.spectrumAnim.ticking = false
	case tea.KeyPressMsg:
		m.lastClickAt = time.Time{}
		m.spectrumAnim.hover = -1
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.searching {
			return m.searchKey(msg)
		}
		switch key {
		case "V":
			m.spectrumHidden = !m.spectrumHidden
			m.spectrumAnim.hover, m.spectrumAnim.rippleAge = -1, -1
			m.status = "频谱已开启"
			if m.spectrumHidden {
				m.status = "频谱已关闭"
			}
			return m, m.command("script-message", "fnmusic-spectrum-toggle")
		case "U":
			return m, m.checkUpdate()
		case "q":
			return m, tea.Quit
		case "?":
			m.showHelp = !m.showHelp
			m.helpScroll = 0
			if m.showHelp && m.buildLabel != "" {
				m.status = "版本：" + m.buildLabel
			}
		case "c":
			if !m.showHelp && m.current < 0 && m.resume.Available() {
				cmd := m.resumePlayback()
				return m, cmd
			}
		case "l":
			if !m.showHelp {
				m.showLyrics = !m.showLyrics
			}
		case "f":
			if !m.showHelp {
				cmd := m.toggleFavorite()
				return m, cmd
			}
		case "1", "2", "3", "4":
			if !m.showHelp && !m.loading && !m.savingFavorite {
				view := map[string]libraryView{"1": allSongs, "2": favoriteSongs, "3": playlists, "4": recentSongs}[key]
				return m.openLibrary(view, feiniu.Playlist{})
			}
		case "up", "k":
			if m.showHelp {
				m.helpScroll = max(0, m.helpScroll-1)
			} else if m.showLyrics {
				m.lyricScroll = max(0, m.lyricScroll-1)
			} else if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.showHelp {
				m.helpScroll = min(m.helpMaxScroll(), m.helpScroll+1)
			} else if m.showLyrics {
				m.lyricScroll = min(max(0, len(m.lyrics)-1), m.lyricScroll+1)
			} else if m.cursor < m.itemCount()-1 {
				m.cursor++
			}
		case "enter":
			if !m.showHelp && !m.showLyrics && !m.loading && !m.savingFavorite && m.itemCount() > 0 {
				if m.library == playlists {
					return m.openLibrary(playlistSongs, m.playlists[m.cursor])
				}
				page := playbackPage{source: m.trackSource(), number: m.page, total: m.total}
				cmd := m.play(slices.Clone(m.tracks), page, m.cursor, 0)
				return m, cmd
			}
		case "space":
			return m, m.command("cycle", "pause")
		case "n":
			cmd := m.skip(1)
			return m, cmd
		case "p":
			cmd := m.skip(-1)
			return m, cmd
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
			if !m.showHelp && !m.loading && !m.savingFavorite {
				m.showLyrics = false
				m.searching = true
				m.input = m.query
				m.status = "输入关键词，Enter 搜索，Esc 取消"
			}
		case "esc":
			if m.showHelp {
				m.showHelp = false
				m.helpScroll = 0
				break
			}
			if m.showLyrics {
				m.showLyrics = false
				break
			}
			if !m.loading && !m.savingFavorite {
				if m.library == playlistSongs {
					return m.openLibrary(playlists, feiniu.Playlist{})
				}
				return m.openLibrary(allSongs, feiniu.Playlist{})
			}
		case "]", "pgdown":
			if m.showHelp {
				m.helpScroll = min(m.helpMaxScroll(), m.helpScroll+max(1, m.height-14))
				break
			}
			if !m.showLyrics && !m.loading && !m.savingFavorite && m.page*pageSize < m.total {
				m.page++
				cmd := m.load()
				return m, cmd
			}
		case "[", "pgup":
			if m.showHelp {
				m.helpScroll = max(0, m.helpScroll-max(1, m.height-14))
				break
			}
			if !m.showLyrics && !m.loading && !m.savingFavorite && m.page > 1 {
				m.page--
				cmd := m.load()
				return m, cmd
			}
		}
	}
	m.libraryScroll = m.libraryStart()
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
		m.library = allSongs
		m.page = 1
		cmd := m.load()
		return m, cmd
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
	if m.demo && m.showLyrics {
		m.queue, m.current = DemoTracks()[:1], 0
		m.lyrics, m.position, m.duration, m.paused = sampleLyrics, 102, 272, true
	}
	w, h := m.width, m.height
	if w < 48 || h < 18 {
		return tea.NewView("终端窗口过小，请调整到至少 48 列 × 18 行。\nq / Ctrl+C 退出")
	}
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color("#80d7bd"))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#94a3b8"))
	selected := lipgloss.NewStyle().Foreground(lipgloss.Color("#b5f3df")).Background(lipgloss.Color("#203c38"))
	line := muted.Render(strings.Repeat("─", w))
	head := "▥ fnmusic / tui"
	if m.version != "" {
		head += " · " + m.version
	}
	if m.demo {
		head += "  [DEMO]"
	}
	modeLabel := "曲库浏览"
	if m.showHelp {
		modeLabel = "快捷键帮助"
	} else if m.showLyrics {
		modeLabel = "歌词播放"
	}
	header := accent.Render(cell(head, w-14)) + muted.Render(cell(modeLabel, 14))
	search := "/ 搜索歌曲、歌手    [ ] 翻页"
	if m.searching {
		search = "/ " + m.input + "▏"
	}
	layout := m.layout()
	bodyHeight, sideWidth, rightWidth := layout.bodyHeight, layout.sideWidth, layout.rightWidth
	mainWidth, listWidth := layout.mainWidth, layout.listWidth
	var rows []string
	if m.showHelp {
		rows = m.helpRows(listWidth, bodyHeight, accent.Render, muted.Render)
	} else if m.showLyrics {
		rows = m.lyricRows(listWidth, bodyHeight)
	} else {
		rows = m.libraryRows(listWidth, bodyHeight, search, selected.Render, muted.Render, accent.Render)
	}
	for len(rows) < bodyHeight {
		rows = append(rows, strings.Repeat(" ", listWidth))
	}
	main := lipgloss.NewStyle().Width(mainWidth).Padding(0, 1).Render(strings.Join(rows, "\n"))
	panels := []string{}
	if sideWidth > 0 {
		nav := make([]string, len(navigation))
		for index, item := range navigation {
			nav[index] = item.text
		}
		if !m.showLyrics {
			view := m.library
			if view == playlistSongs {
				view = playlists
			}
			i := int(view) + 2
			nav[i] = "> " + nav[i]
		}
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
		track := m.queue[m.current]
		current = track.Title + " · " + track.Artist()
		if track.Favorite {
			current = "♥ " + current
		}
	}
	if rightWidth > 0 {
		now := []string{"正在播放", "", current}
		if m.current >= 0 {
			now = append(now, "", m.queue[m.current].Album.Name, m.queue[m.current].Spec())
			if m.mode == 2 {
				now = append(now, "", "接下来 · 随机选歌")
			} else if m.current+1 < len(m.queue) {
				now = append(now, "", "接下来")
				for i := m.current + 1; i < len(m.queue) && i < m.current+5; i++ {
					now = append(now, m.queue[i].Title)
				}
			} else if m.queuePage.hasNext() && m.mode == 0 {
				now = append(now, "", "接下来 · 第 "+fmt.Sprint(m.queuePage.number+1)+" 页")
			}
		} else {
			now = append(now, "", "选择歌曲后按 Enter")
			if m.resume.Available() {
				now = append(now, "", "c 续播 "+clock(m.resume.Seconds), m.resume.Track.Title)
			}
		}
		now = now[:min(len(now), bodyHeight)]
		for len(now) < bodyHeight {
			now = append(now, "")
		}
		for i := range now {
			if m.showLyrics {
				now[i] = " " + cell(now[i], rightWidth-2) + muted.Render("│")
			} else {
				now[i] = muted.Render("│ ") + cell(now[i], rightWidth-2)
			}
		}
		if m.showLyrics {
			panels = []string{strings.Join(now, "\n"), main}
		} else {
			panels = append(panels, strings.Join(now, "\n"))
		}
	}
	playState := "▶"
	if m.paused {
		playState = "Ⅱ"
	}
	mode := playbackModes[m.mode]
	info := cell(playState+" "+current, w-25) + muted.Render(cell(mode+fmt.Sprintf(" VOL %.0f%%", m.volume), 25))
	barWidth := w - 14
	filled := 0
	if m.duration > 0 {
		filled = max(0, min(barWidth-1, int(float64(barWidth-1)*m.position/m.duration)))
	}
	knob := "●"
	if m.paused || m.duration <= 0 {
		knob = "○"
	}
	track := lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B"))
	thumb := lipgloss.NewStyle().Foreground(lipgloss.Color("#D1FAE5"))
	progress := accent.Render(clock(m.position)) + " " + accent.Render(strings.Repeat("━", filled)) + thumb.Render(knob) + track.Render(strings.Repeat("─", barWidth-filled-1)) + " " + muted.Render(clock(m.duration))
	var help string
	switch {
	case m.showHelp:
		help = "?/Esc 返回  q 退出"
		if m.helpMaxScroll() > 0 {
			help = "?/Esc 返回  ↑↓ 滚动  q 退出"
		}
	case m.showLyrics:
		if len(m.lyrics) > 0 && m.lyrics[0].ms < 0 {
			help = "l/Esc 返回  ↑↓ 滚动  ←→ 跳转  Space 暂停  +/- 音量  ? 快捷键"
			if w < 62 {
				help = "l/Esc 返回  ↑↓ 滚动  +/- 音量  ? 快捷键"
			}
		} else if w < 54 {
			help = "l/Esc 返回  Space 暂停  +/- 音量  ? 快捷键"
		} else if w < 76 {
			help = "l/Esc 返回  ←→ 跳转  Space 暂停  +/- 音量  ? 快捷键"
		} else {
			help = "l/Esc 返回  ←→ 跳转  Space 暂停  n/p 切歌  +/- 音量  ? 快捷键  q 退出"
		}
	case w < 80:
		help = "1 曲库  2 收藏  3 歌单  4 最近  ? 快捷键\n↑↓ 选择  Enter 打开  l 歌词  +/- 音量"
	case w < 84:
		help = "↑↓ 选择  Enter 打开  l 歌词  f 收藏  / 搜索  +/- 音量  ? 快捷键  q 退出"
	default:
		help = "↑↓ 选择  Enter 打开  1–4 曲库  l 歌词  f 收藏  / 搜索  +/- 音量  ? 快捷键  q 退出"
	}
	status := m.status
	if m.updateNotice != "" {
		status += " · " + m.updateNotice
	}
	if m.current < 0 && !m.busy && m.resume.Available() {
		status = "c 续播 " + clock(m.resume.Seconds) + " " + m.resume.Track.Title + " · " + status
	}
	spectrum := line
	if layout.spectrumHeight > 0 {
		spectrum = strings.Join(m.spectrumRows(w, layout.spectrumHeight), "\n")
	}
	content := strings.Join([]string{header, line, lipgloss.JoinHorizontal(lipgloss.Top, panels...), line, info, progress, spectrum, muted.Render(help), accent.Render(cell(status, w))}, "\n")
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if layout.spectrumHeight > 0 {
		v.MouseMode = tea.MouseModeAllMotion
	}
	v.WindowTitle = "fnmusic-tui"
	if m.version != "" {
		v.WindowTitle += " " + m.version
	}
	return v
}

func DemoTracks() []feiniu.Track {
	names := [][4]string{{"晚风经过", "北屿", "夜航日记", "272000"}, {"海岸线", "留声计划", "蓝色时刻", "228000"}, {"雨后散步", "林间来信", "四季慢行", "246000"}, {"凌晨两点", "陈未", "城市切片", "312000"}, {"留一盏灯", "北屿", "夜航日记", "236000"}, {"山间来信", "南方邮差", "未寄出的信", "260000"}, {"无人车站", "迟到的夏天", "回程", "217000"}, {"银河漫游", "Signal Park", "Orbit", "378000"}}
	tracks := make([]feiniu.Track, len(names))
	for i, n := range names {
		tracks[i] = feiniu.Track{Favorite: i == 0 || i == 3 || i == 7, GUID: fmt.Sprint(i), Title: n[0], Album: feiniu.Named{Name: n[2]}, Artists: []feiniu.Named{{Name: n[1]}}}
		_ = tracks[i].Duration.UnmarshalJSON([]byte(n[3]))
	}
	return tracks
}
