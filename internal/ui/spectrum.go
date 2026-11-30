package ui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/player"
)

func (m Model) spectrumRows(width, height int) []string {
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B"))
	peakStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#CEEAF5"))
	colors := []string{"#355F91", "#417FAE", "#559FC2", "#7FC9D9", "#B4EFF0"}
	state := "实时 · V 隐藏"
	if m.paused {
		state = "暂停 · V 隐藏"
	}
	rows := []string{muted.Render(cell("  音频频谱", width-ansi.StringWidth(state)-2) + state + "  ")}
	columns := min(player.SpectrumBands, (width-3)/2)
	chartWidth, left := width-4, 2
	barCells := chartWidth - columns + 1
	levels, peaks := make([]float64, columns), make([]float64, columns)
	if !m.paused && len(m.spectrum.Levels) > 0 {
		for column := range columns {
			start, end := column*player.SpectrumBands/columns, (column+1)*player.SpectrumBands/columns
			for index := start; index < end; index++ {
				levels[column] = max(levels[column], m.spectrum.Levels[index])
				peaks[column] = max(peaks[column], m.spectrum.Peaks[index])
			}
		}
	}
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	for row := range height {
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(colors[(height-row-1)*(len(colors)-1)/max(1, height-1)]))
		var line strings.Builder
		line.WriteString(strings.Repeat(" ", left))
		for column := range columns {
			barWidth := (column+1)*barCells/columns - column*barCells/columns
			fill := min(8, max(0, int(levels[column]*float64(height*8))-(height-row-1)*8))
			peakRow := height - int(math.Ceil(peaks[column]*float64(height)))
			if peaks[column] > levels[column]+0.05 && peakRow == row {
				line.WriteString(peakStyle.Render(strings.Repeat("▔", barWidth)))
			} else {
				line.WriteString(style.Render(strings.Repeat(string(blocks[fill]), barWidth)))
			}
			if column < columns-1 {
				line.WriteByte(' ')
			}
		}
		line.WriteString(strings.Repeat(" ", width-left-chartWidth))
		rows = append(rows, line.String())
	}
	axis := cell("低频", (chartWidth-4)/2) + cell("中频", chartWidth-4-(chartWidth-4)/2) + "高频"
	rows = append(rows, muted.Render(strings.Repeat(" ", left)+axis+strings.Repeat(" ", width-left-chartWidth)))
	return rows
}
