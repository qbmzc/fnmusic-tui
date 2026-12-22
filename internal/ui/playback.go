package ui

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

type playbackPage struct {
	source trackSource
	number int
	total  int
}

func (p playbackPage) hasNext() bool {
	return p.number > 0 && p.number*pageSize < p.total
}

func (m *Model) resumePlayback() tea.Cmd {
	point := m.resume
	queue, page, index := []feiniu.Track{point.Track}, playbackPage{}, 0
	if len(point.Queue) > 0 {
		queue = point.Queue
		index = slices.IndexFunc(queue, func(track feiniu.Track) bool { return track.GUID == point.Track.GUID })
		page = playbackPage{
			source: trackSource{view: libraryView(point.Source.Library), query: point.Source.Query, playlistGUID: point.Source.PlaylistGUID},
			number: point.Source.Page, total: point.Source.Total,
		}
	}
	if page.number == 0 && len(queue) == 1 && !m.demo && !m.busy {
		m.busy = true
		m.status = "旧续播记录缺少来源，正在全部歌曲中恢复队列…"
		return func() tea.Msg {
			ctx := context.Background()
			for number := 1; ; number++ {
				result, err := m.api.Tracks(ctx, "", number, pageSize)
				if err != nil {
					return playedMsg{err: fmt.Errorf("恢复续播队列失败：%w", err)}
				}
				index := slices.IndexFunc(result.List, func(track feiniu.Track) bool { return track.GUID == point.Track.GUID })
				if index >= 0 {
					page := playbackPage{source: trackSource{view: allSongs}, number: number, total: int(result.Total)}
					return m.openTrack(ctx, result.List, page, index, point.Seconds)
				}
				if number*pageSize >= int(result.Total) || len(result.List) == 0 {
					return playedMsg{err: errors.New("全部歌曲中找不到续播歌曲，请从列表重新选择")}
				}
			}
		}
	}
	return m.play(queue, page, index, point.Seconds)
}

func (m *Model) play(queue []feiniu.Track, page playbackPage, index int, startSeconds float64) tea.Cmd {
	if m.demo {
		m.status = "演示模式 · 真实播放请先 login"
		return nil
	}
	if m.busy || index < 0 || index >= len(queue) {
		return nil
	}
	m.busy = true
	m.status = "正在打开音频…"
	return func() tea.Msg {
		return m.openTrack(context.Background(), queue, page, index, startSeconds)
	}
}

func (m Model) openTrack(ctx context.Context, queue []feiniu.Track, page playbackPage, index int, startSeconds float64) playedMsg {
	track := queue[index]
	address, headers, err := m.api.Stream(ctx, track.GUID)
	if err == nil && track.IsCue {
		offset, err := m.api.CueOffset(ctx, track)
		if err != nil {
			return playedMsg{err: fmt.Errorf("定位 CUE 曲目失败：%w", err)}
		}
		address = player.CueSegment(address, offset, time.Duration(track.Duration)*time.Millisecond)
	}
	if err == nil {
		err = m.engine.SetMetadata(player.MediaMetadata{Title: track.Title, Artist: track.Artist(), Album: track.Album.Name})
	}
	if err == nil {
		err = m.engine.Play(address, headers, startSeconds)
	}
	return playedMsg{index: index, queue: queue, page: page, err: err}
}

func (m *Model) skip(offset int) tea.Cmd {
	if m.current < 0 || m.savingFavorite {
		return nil
	}
	return m.advancePlayback(m.current + offset)
}

func (m *Model) advancePlayback(index int) tea.Cmd {
	if m.busy || m.demo {
		return nil
	}
	if m.mode == 2 && index == m.current+1 {
		return m.randomPlayback()
	}
	if index >= 0 && index < len(m.queue) {
		return m.play(m.queue, m.queuePage, index, 0)
	}

	page := m.queuePage
	if index == len(m.queue) && page.hasNext() {
		page.number++
	} else if index == -1 && page.number > 1 {
		page.number--
	} else {
		return nil
	}

	target := 0
	if index < 0 {
		target = -1
	}
	return m.playPage(page, target)
}

func (m *Model) randomPlayback() tea.Cmd {
	page := m.queuePage
	total, current := len(m.queue), m.current
	if page.number > 0 {
		total = page.total
		current += (page.number - 1) * pageSize
	}
	if total <= 1 {
		return m.play(m.queue, page, m.current, 0)
	}
	index := rand.IntN(total - 1)
	if index >= current {
		index++
	}
	if page.number == 0 {
		return m.play(m.queue, page, index, 0)
	}
	number, target := index/pageSize+1, index%pageSize
	if number == page.number {
		return m.play(m.queue, page, target, 0)
	}
	page.number = number
	return m.playPage(page, target)
}

func (m *Model) playPage(page playbackPage, index int) tea.Cmd {
	m.busy = true
	m.status = fmt.Sprintf("正在加载第 %d 页歌曲…", page.number)
	return func() tea.Msg {
		ctx := context.Background()
		result, err := page.source.fetch(ctx, m.api, page.number)
		if err != nil {
			return playedMsg{err: fmt.Errorf("加载第 %d 页失败：%w", page.number, err)}
		}
		if len(result.List) == 0 {
			return playedMsg{err: errors.New("没有更多歌曲")}
		}
		page.total = int(result.Total)
		if index < 0 {
			index = len(result.List) - 1
		}
		return m.openTrack(ctx, result.List, page, index, 0)
	}
}

func (m *Model) followPlayback() {
	page := m.queuePage
	if m.current < 0 || page.number == 0 || m.loading || m.searching || m.trackSource() != page.source {
		return
	}
	if m.page != page.number {
		m.tracks = slices.Clone(m.queue)
		m.page, m.total = page.number, page.total
		m.cursor = m.current
		return
	}
	guid := m.queue[m.current].GUID
	for i, track := range m.tracks {
		if track.GUID == guid {
			m.cursor = i
			break
		}
	}
}
