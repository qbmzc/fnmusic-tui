package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
)

type playbackPage struct {
	source trackSource
	number int
	total  int
}

func (p playbackPage) hasNext() bool {
	return p.number > 0 && p.number*pageSize < p.total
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
	address, headers, err := m.api.Stream(ctx, queue[index].GUID)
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
		target := 0
		if index < 0 {
			target = len(result.List) - 1
		}
		return m.openTrack(ctx, result.List, page, target, 0)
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
