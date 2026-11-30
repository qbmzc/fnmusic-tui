package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type shortcut struct {
	key  string
	desc string
}

type shortcutGroup struct {
	title string
	items []shortcut
}

var shortcutGroups = []shortcutGroup{
	{
		title: "播放控制",
		items: []shortcut{
			{"Enter", "播放歌曲 / 打开歌单"},
			{"Space", "暂停 / 继续播放"},
			{"n / p", "下一首 / 上一首"},
			{"← / →", "快退 / 快进 5 秒"},
			{"+ / = / -", "音量加 / 减 5%"},
			{"r", "顺序 / 单曲 / 随机播放"},
			{"c", "从上次进度续播"},
			{"f", "收藏 / 取消收藏"},
			{"鼠标点击", "进度条 / 歌词跳转"},
		},
	},
	{
		title: "浏览与界面",
		items: []shortcut{
			{"↑↓ / k j", "上下选择 / 滚动（或滚轮）"},
			{"1 – 4", "歌曲 / 收藏 / 歌单 / 最近"},
			{"[ / ]", "翻页（或 PgUp / PgDn）"},
			{"/", "搜索歌曲或歌手"},
			{"l", "打开 / 关闭歌词页"},
			{"? / U / V", "帮助 / 更新 / 频谱开关"},
			{"Esc", "返回上一级 / 关闭页面"},
			{"q / Ctrl+C", "退出程序"},
			{"单击 / 双击", "选中 / 播放或打开歌单"},
		},
	},
}

const helpTwoColMinWidth = 76

func helpLineCount(width int) int {
	if width >= helpTwoColMinWidth {
		return max(len(shortcutGroups[0].items)+1, len(shortcutGroups[1].items)+1)
	}
	total := len(shortcutGroups) - 1
	for _, g := range shortcutGroups {
		total += len(g.items) + 1
	}
	return total
}

func (m Model) helpMaxScroll() int {
	listWidth := m.width - 2
	bodyHeight := m.height - 12
	if listWidth <= 0 || bodyHeight <= 2 {
		return 0
	}
	return max(0, helpLineCount(listWidth)-(bodyHeight-2))
}

func helpContent(width int, accent, heading func(...string) string) []string {
	renderGroup := func(g shortcutGroup, colWidth int) []string {
		rows := []string{heading(cell(g.title, colWidth))}
		const keyWidth = 12
		descWidth := max(1, colWidth-keyWidth)
		for _, item := range g.items {
			rows = append(rows, accent(cell(item.key, keyWidth))+cell(item.desc, descWidth))
		}
		return rows
	}

	if width >= helpTwoColMinWidth {
		const gap = 2
		colWidth := (width - gap) / 2
		left := renderGroup(shortcutGroups[0], colWidth)
		right := renderGroup(shortcutGroups[1], colWidth)
		n := max(len(left), len(right))
		rows := make([]string, 0, n)
		pad := strings.Repeat(" ", gap)
		blank := strings.Repeat(" ", colWidth)
		for i := 0; i < n; i++ {
			l, r := blank, blank
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			rows = append(rows, l+pad+r)
		}
		return rows
	}

	var rows []string
	for i, g := range shortcutGroups {
		if i > 0 {
			rows = append(rows, strings.Repeat(" ", width))
		}
		rows = append(rows, renderGroup(g, width)...)
	}
	return rows
}

func (m Model) helpRows(width, height int, accent, muted func(...string) string) []string {
	heading := lipgloss.NewStyle().Bold(true).Render
	body := helpContent(width, accent, heading)
	avail := max(1, height-2)
	maxScroll := max(0, len(body)-avail)
	scroll := min(m.helpScroll, maxScroll)

	hint := "按 ? 或 Esc 返回"
	if maxScroll > 0 {
		hint = fmt.Sprintf("↑↓ 滚动 · %d–%d / %d", scroll+1, min(len(body), scroll+avail), len(body))
	}
	hintWidth := ansi.StringWidth(hint)
	titleRow := heading(cell("快捷键说明", max(1, width-hintWidth))) + muted(hint)
	rows := []string{titleRow, strings.Repeat(" ", width)}
	end := min(len(body), scroll+avail)
	return append(rows, body[scroll:end]...)
}
