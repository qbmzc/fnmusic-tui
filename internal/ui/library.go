package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
)

type libraryView uint8

const (
	allSongs libraryView = iota
	favoriteSongs
	playlists
	recentSongs
	playlistSongs
)

const pageSize = 50

type trackSource struct {
	view         libraryView
	query        string
	playlistGUID string
}

func (m Model) trackSource() trackSource {
	source := trackSource{view: m.library, query: m.query}
	if m.library == playlistSongs {
		source.playlistGUID = m.playlist.GUID
	}
	return source
}

func (s trackSource) fetch(ctx context.Context, api *feiniu.Client, page int) (feiniu.Page, error) {
	switch s.view {
	case recentSongs:
		return api.PlayHistory(ctx, page, pageSize)
	case favoriteSongs:
		return api.Favorites(ctx, page, pageSize)
	case playlistSongs:
		return api.PlaylistTracks(ctx, s.playlistGUID, page, pageSize)
	default:
		return api.Tracks(ctx, s.query, page, pageSize)
	}
}

type favoriteMsg struct {
	guid     string
	favorite bool
	err      error
}

func (m Model) openLibrary(view libraryView, playlist feiniu.Playlist) (tea.Model, tea.Cmd) {
	m.library, m.playlist = view, playlist
	m.query, m.page, m.cursor = "", 1, 0
	m.showLyrics, m.showHelp = false, false
	if m.queuePage.number > 0 && m.trackSource() == m.queuePage.source {
		m.page = m.queuePage.number
	}
	cmd := m.load()
	return m, cmd
}

func (m Model) itemCount() int {
	if m.library == playlists {
		return len(m.playlists)
	}
	return len(m.tracks)
}

func (m Model) libraryTitle() string {
	if m.query != "" {
		return "搜索: " + m.query
	}
	switch m.library {
	case favoriteSongs:
		return "我的收藏"
	case playlists:
		return "我的歌单"
	case recentSongs:
		return "最近播放"
	case playlistSongs:
		return "歌单 / " + m.playlist.Name
	default:
		return "所有歌曲"
	}
}

func (m *Model) load() tea.Cmd {
	m.libraryScroll = 0
	if m.demo {
		m.tracks = nil
		m.playlists = nil
		if m.library == playlists {
			m.playlists = []feiniu.Playlist{{GUID: "night", Name: "夜间漫游", TrackCount: 4}}
		} else if m.library == recentSongs {
			m.tracks = DemoTracks()[:3]
		} else {
			for i, t := range DemoTracks() {
				if m.library == favoriteSongs && !t.Favorite {
					continue
				}
				if m.library == playlistSongs && i >= 4 {
					break
				}
				if strings.Contains(strings.ToLower(t.Title+" "+t.Artist()), strings.ToLower(m.query)) {
					m.tracks = append(m.tracks, t)
				}
			}
		}
		m.total = m.itemCount()
		m.cursor = 0
		m.status = "演示曲库 · 无音频输出"
		return nil
	}
	m.loading = true
	m.status = "正在加载…"
	m.tracks, m.playlists = nil, nil
	m.cursor = 0
	return m.fetch()
}

func (m Model) fetch() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if m.library == playlists {
			p, err := m.api.Playlists(ctx, m.page, pageSize)
			return tracksMsg{playlists: p.List, total: int(p.Total), err: err}
		}
		p, err := m.trackSource().fetch(ctx, m.api, m.page)
		return tracksMsg{tracks: p.List, total: int(p.Total), err: err}
	}
}

func (m *Model) toggleFavorite() tea.Cmd {
	if m.demo {
		m.status = "演示模式 · 收藏需登录真实服务器"
		return nil
	}
	if m.loading || m.savingFavorite || m.busy {
		return nil
	}
	var track feiniu.Track
	if m.showLyrics && m.current >= 0 {
		track = m.queue[m.current]
	} else if !m.showLyrics && m.library != playlists && len(m.tracks) > 0 {
		track = m.tracks[m.cursor]
	} else {
		m.status = "请先选择一首歌曲"
		return nil
	}
	m.savingFavorite = true
	m.status = "正在更新收藏…"
	return func() tea.Msg {
		favorite := !track.Favorite
		err := m.api.SetFavorite(context.Background(), track.GUID, favorite)
		return favoriteMsg{track.GUID, favorite, err}
	}
}

func (m *Model) applyFavorite(msg favoriteMsg) tea.Cmd {
	m.savingFavorite = false
	if msg.err != nil {
		m.status = fmt.Sprintf("更新收藏失败：%v", msg.err)
		return nil
	}
	// Playback and browsing retain separate copies of their tracks.
	for _, tracks := range [][]feiniu.Track{m.tracks, m.queue} {
		for i := range tracks {
			if tracks[i].GUID == msg.guid {
				tracks[i].Favorite = msg.favorite
			}
		}
	}
	m.status = "已取消收藏"
	if msg.favorite {
		m.status = "已收藏"
	}
	if m.library == favoriteSongs {
		if !msg.favorite && len(m.tracks) == 1 && m.page > 1 {
			m.page--
		}
		return m.load()
	}
	return nil
}

func (m Model) libraryRows(width, height int, search string, selected, muted, accent func(...string) string) []string {
	displayRows := max(1, height-4)
	start := m.libraryStart()
	heading := "#   歌曲 / 歌手"
	end := "  时长"
	if m.library == playlists {
		heading, end = "#   歌单", "  曲数"
	}
	rows := []string{
		accent(cell(m.libraryTitle()+fmt.Sprintf(" / %d", m.total), width)),
		muted(cell(search, width)),
		muted(cell(heading, width-6) + end),
	}
	for i := start; i < m.itemCount() && i < start+displayRows; i++ {
		prefix := fmt.Sprintf(" %02d ", i+1)
		var text string
		if m.library == playlists {
			p := m.playlists[i]
			text = prefix + cell(p.Name, width-11) + fmt.Sprintf(" %6d", p.TrackCount)
		} else {
			t := m.tracks[i]
			if m.current >= 0 && t.GUID == m.queue[m.current].GUID {
				prefix = ">" + prefix[1:]
			}
			name := t.Title + " · " + t.Artist()
			if t.Favorite {
				name = "♥ " + name
			}
			text = prefix + cell(name, width-11) + " " + clock(float64(t.Duration)/1000)
		}
		line := cell(text, width)
		if i == m.cursor {
			line = selected(line)
		}
		rows = append(rows, line)
	}
	if m.itemCount() == 0 && !m.loading {
		empty := "没有歌曲"
		switch m.library {
		case playlists:
			empty = "没有歌单"
		case recentSongs:
			empty = "暂无播放记录"
		}
		rows = append(rows, muted(cell(empty, width)))
	}
	for len(rows) < height-1 {
		rows = append(rows, strings.Repeat(" ", width))
	}
	return append(rows, muted(cell(fmt.Sprintf("第 %d / %d 页 · [ ] 翻页", m.page, max(1, (m.total+pageSize-1)/pageSize)), width)))
}
