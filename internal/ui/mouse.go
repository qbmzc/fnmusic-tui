package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var navigation = []struct{ text, key string }{
	{"音乐库", ""}, {"", ""},
	{"1 所有歌曲", "1"}, {"2 我的收藏", "2"}, {"3 我的歌单", "3"}, {"4 最近播放", "4"},
	{"", ""}, {"l 歌词", "l"}, {"f 收藏 / 取消", "f"}, {"/ 搜索", "/"}, {"", ""},
	{"n / p 切歌", "n"}, {"+ / - 音量", "+"}, {"r 播放模式", "r"}, {"? 快捷键", "?"},
}

var playbackModes = []string{"顺序播放", "单曲循环", "随机播放"}

type panelLayout struct {
	bodyHeight, sideWidth, rightWidth int
	mainWidth, listWidth, mainX       int
	volumeX                           int
	spectrumHeight                    int
}

func (m Model) layout() panelLayout {
	layout := panelLayout{bodyHeight: m.height - 12}
	if !m.demo && !m.showHelp && !m.spectrumHidden && m.current >= 0 && m.height >= 22 {
		layout.spectrumHeight = min(5, (m.height-18)/2)
		layout.bodyHeight -= layout.spectrumHeight + 1
	}
	switch {
	case m.showHelp:
	case m.showLyrics:
		if m.width >= 90 {
			layout.rightWidth, layout.mainX = 27, 27
		}
	case m.width >= 105:
		layout.sideWidth, layout.rightWidth, layout.mainX = 17, 27, 17
	case m.width >= 78:
		layout.sideWidth, layout.mainX = 17, 17
	}
	layout.mainWidth = m.width - layout.sideWidth - layout.rightWidth
	layout.listWidth = layout.mainWidth - 2
	layout.volumeX = m.width - 25 + ansi.StringWidth(playbackModes[m.mode]) + 1
	return layout
}

func (m Model) libraryStart() int {
	return max(0, min(m.libraryScroll, m.cursor), m.cursor-max(1, m.layout().bodyHeight-4)+1)
}

func (m Model) mouseClick(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if mouse.Button != tea.MouseLeft || m.width < 48 || m.height < 18 || m.searching || mouse.X < 0 || mouse.X >= m.width || mouse.Y < 0 || mouse.Y >= m.height {
		return m, nil
	}
	double := mouse.X == m.lastClick.X && mouse.Y == m.lastClick.Y && time.Since(m.lastClickAt) < 400*time.Millisecond
	m.lastClickAt = time.Time{}
	layout := m.layout()
	if layout.spectrumHeight > 0 && mouse.Y >= layout.bodyHeight+6 && mouse.Y <= layout.bodyHeight+5+layout.spectrumHeight {
		if column, ok := m.spectrumColumnAt(mouse.X); ok {
			m.spectrumAnim.hover = column
			m.spectrumAnim.rippleCol, m.spectrumAnim.rippleAge = column, 0
			if !m.spectrumAnim.ticking {
				m.spectrumAnim.ticking = true
				return m, spectrumTick()
			}
			return m, nil
		}
	}
	if mouse.Y == layout.bodyHeight+4 && m.current >= 0 && m.duration > 0 {
		start, width := ansi.StringWidth(clock(m.position))+1, m.width-14
		if mouse.X >= start && mouse.X < start+width {
			return m, m.command("seek", float64(mouse.X-start)*m.duration/float64(width-1), "absolute+exact")
		}
	}
	if mouse.Y == layout.bodyHeight+3 {
		switch {
		case mouse.X < 2 && m.current >= 0:
			return m.Update(tea.KeyPressMsg{Code: tea.KeySpace})
		case mouse.X >= m.width-25 && mouse.X < layout.volumeX:
			return m.Update(tea.KeyPressMsg{Code: 'r'})
		case m.current >= 0 && mouse.X < m.width-25:
			return m.Update(tea.KeyPressMsg{Code: 'l'})
		}
	}
	row := mouse.Y - 2
	if row < 0 || row >= layout.bodyHeight {
		return m, nil
	}
	if mouse.X >= 0 && mouse.X < layout.sideWidth-2 && row < len(navigation) {
		key := navigation[row].key
		if key == "n" && mouse.X >= 4 {
			key = "p"
		} else if key == "+" && mouse.X >= 4 {
			key = "-"
		}
		if key != "" {
			return m.Update(tea.KeyPressMsg{Code: []rune(key)[0]})
		}
		return m, nil
	}
	if mouse.X <= layout.mainX || mouse.X >= layout.mainX+layout.mainWidth-1 || m.showHelp {
		return m, nil
	}
	if m.showLyrics {
		if m.current < 0 || m.lyricLoading || m.lyricErr != nil || len(m.lyrics) == 0 || m.lyrics[0].ms < 0 {
			return m, nil
		}
		at := 2
		for _, index := range m.lyricWindow(layout.listWidth, layout.bodyHeight) {
			count := len(lyricBlock(m.lyrics[index], layout.listWidth, index == activeLyric(m.lyrics, m.position), m.position))
			if row >= at && row < at+count {
				return m, m.command("seek", float64(m.lyrics[index].ms)/1000, "absolute+exact")
			}
			at += count
		}
		return m, nil
	}
	if row == 1 {
		return m.Update(tea.KeyPressMsg{Code: '/'})
	}
	if row == layout.bodyHeight-1 {
		key := tea.KeyPgDown
		if mouse.X < layout.mainX+layout.mainWidth/2 {
			key = tea.KeyPgUp
		}
		return m.Update(tea.KeyPressMsg{Code: key})
	}
	index := m.libraryStart() + row - 3
	if m.loading || m.savingFavorite || row < 3 || index >= m.itemCount() {
		return m, nil
	}
	m.libraryScroll = m.libraryStart()
	m.cursor = index
	if double {
		return m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	m.lastClick, m.lastClickAt = mouse, time.Now()
	return m, nil
}

func FilterMouseMotion(m tea.Model, msg tea.Msg) tea.Msg {
	model, ok := m.(Model)
	if !ok {
		return msg
	}
	motion, ok := msg.(tea.MouseMotionMsg)
	if !ok {
		return msg
	}
	if model.spectrumHoverAt(motion.Mouse()) == model.spectrumAnim.hover {
		return nil
	}
	return msg
}

func (m Model) spectrumHoverAt(mouse tea.Mouse) int {
	layout := m.layout()
	if layout.spectrumHeight > 0 && !m.searching && mouse.Y >= layout.bodyHeight+6 && mouse.Y <= layout.bodyHeight+5+layout.spectrumHeight {
		if column, ok := m.spectrumColumnAt(mouse.X); ok {
			return column
		}
	}
	return -1
}

func (m Model) mouseMotion(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	m.spectrumAnim.hover = m.spectrumHoverAt(mouse)
	return m, nil
}

func (m Model) mouseWheel(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	m.lastClickAt = time.Time{}
	if m.width < 48 || m.height < 18 || m.searching || mouse.X < 0 || mouse.X >= m.width || mouse.Y < 0 || mouse.Y >= m.height {
		return m, nil
	}
	key := tea.KeyDown
	if mouse.Button == tea.MouseWheelUp {
		key = tea.KeyUp
	} else if mouse.Button != tea.MouseWheelDown {
		return m, nil
	}
	layout := m.layout()
	if mouse.Y == layout.bodyHeight+3 && mouse.X >= layout.volumeX {
		code := '-'
		if key == tea.KeyUp {
			code = '+'
		}
		return m.Update(tea.KeyPressMsg{Code: code})
	}
	if mouse.Y < 2 || mouse.Y >= 2+layout.bodyHeight || mouse.X <= layout.mainX || mouse.X >= layout.mainX+layout.mainWidth-1 {
		return m, nil
	}
	return m.Update(tea.KeyPressMsg{Code: key})
}
