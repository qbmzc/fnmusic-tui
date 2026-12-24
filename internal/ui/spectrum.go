package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/player"
)

const (
	// Matches the 0.075s publish timer in spectrum.lua.
	spectrumTickInterval = 75 * time.Millisecond
	spectrumRippleTicks  = 16
)

type spectrumTickMsg struct{}

func spectrumTick() tea.Cmd {
	return tea.Tick(spectrumTickInterval, func(time.Time) tea.Msg { return spectrumTickMsg{} })
}

type spectrumAnim struct {
	levels    []float64
	tick      int
	pulse     float64
	bassAvg   float64
	hover     int
	rippleCol int
	rippleAge int
	ticking   bool
}

type spectrumRGB struct{ r, g, b float64 }

type spectrumShadeSet struct {
	body, hot, dim lipgloss.Style
}

var (
	spectrumPalette = []string{"#FF6B6B", "#FFA94D", "#FFE066", "#8CE99A", "#4DD4C4", "#5CC8FF", "#9B8CFF", "#F783AC"}
	spectrumShades  [player.SpectrumBands][5]spectrumShadeSet
	spectrumMuted   = lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B"))
	spectrumInfo    = lipgloss.NewStyle().Foreground(lipgloss.Color("#CEEAF5"))
	spectrumPeak    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF"))
	spectrumHover   = lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
)

func init() {
	for band := range player.SpectrumBands {
		hue := spectrumHue(band)
		for shade := range 5 {
			t := float64(shade) / 4
			body := spectrumBlend(spectrumBlend(hue, spectrumRGB{15, 23, 42}, 0.32-0.27*t), spectrumRGB{255, 255, 255}, 0.05*t)
			spectrumShades[band][shade] = spectrumShadeSet{
				body: lipgloss.NewStyle().Foreground(lipgloss.Color(spectrumHex(body))),
				hot:  lipgloss.NewStyle().Foreground(lipgloss.Color(spectrumHex(spectrumBlend(body, spectrumRGB{255, 255, 255}, 0.22)))),
				dim:  lipgloss.NewStyle().Foreground(lipgloss.Color(spectrumHex(spectrumBlend(body, spectrumRGB{15, 23, 42}, 0.58)))),
			}
		}
	}
}

func spectrumHue(band int) spectrumRGB {
	position := float64(band) / float64(player.SpectrumBands-1) * float64(len(spectrumPalette)-1)
	lower := int(position)
	if lower >= len(spectrumPalette)-1 {
		return spectrumParse(spectrumPalette[len(spectrumPalette)-1])
	}
	return spectrumBlend(spectrumParse(spectrumPalette[lower]), spectrumParse(spectrumPalette[lower+1]), position-float64(lower))
}

func spectrumParse(value string) spectrumRGB {
	red, _ := strconv.ParseUint(value[1:3], 16, 8)
	green, _ := strconv.ParseUint(value[3:5], 16, 8)
	blue, _ := strconv.ParseUint(value[5:7], 16, 8)
	return spectrumRGB{float64(red), float64(green), float64(blue)}
}

func spectrumBlend(from, to spectrumRGB, amount float64) spectrumRGB {
	return spectrumRGB{
		r: from.r + (to.r-from.r)*amount,
		g: from.g + (to.g-from.g)*amount,
		b: from.b + (to.b-from.b)*amount,
	}
}

func spectrumHex(value spectrumRGB) string {
	channel := func(v float64) int { return max(0, min(255, int(math.Round(v)))) }
	return fmt.Sprintf("#%02X%02X%02X", channel(value.r), channel(value.g), channel(value.b))
}

func formatFrequency(hz float64) string {
	if hz < 1000 {
		return fmt.Sprintf("%.0f Hz", hz)
	}
	value := strconv.FormatFloat(hz/1000, 'f', 1, 64)
	value = strings.TrimSuffix(value, ".0")
	return value + " kHz"
}

func (m Model) spectrumAnimates() bool {
	if m.layout().spectrumHeight <= 0 {
		return false
	}
	return !m.paused || m.spectrumAnim.rippleAge >= 0
}

func (m *Model) receiveSpectrum() tea.Cmd {
	anim := &m.spectrumAnim
	if len(anim.levels) != player.SpectrumBands || m.paused {
		anim.levels = append([]float64(nil), m.spectrum.Levels...)
	}
	if !m.spectrumAnimates() || anim.ticking {
		return nil
	}
	anim.ticking = true
	return spectrumTick()
}

func (anim spectrumAnim) idle() bool {
	if anim.rippleAge >= 0 || anim.pulse > 0.01 {
		return false
	}
	for _, level := range anim.levels {
		if level > 0.002 {
			return false
		}
	}
	return true
}

func (m *Model) advanceSpectrum() bool {
	anim := &m.spectrumAnim
	if !m.spectrumAnimates() {
		return false
	}
	anim.tick++
	if anim.rippleAge >= 0 {
		anim.rippleAge++
		if anim.rippleAge > spectrumRippleTicks {
			anim.rippleAge = -1
		}
	}
	if !m.paused {
		for index := range anim.levels {
			target := m.spectrum.Levels[index]
			diff := target - anim.levels[index]
			gain := 0.55
			if diff < 0 {
				gain = 0.32
			}
			if math.Abs(diff) < 0.002 {
				anim.levels[index] = target
			} else {
				anim.levels[index] += diff * gain
			}
		}
		bass := 0.0
		for _, level := range anim.levels[:player.SpectrumBands/6] {
			bass += level
		}
		bass /= float64(player.SpectrumBands / 6)
		if bass > 0.1 && bass > anim.bassAvg*1.25+0.03 && anim.pulse < 0.25 {
			anim.pulse = 1
		}
		anim.bassAvg = anim.bassAvg*0.88 + bass*0.12
		anim.pulse *= 0.78
	}
	return m.spectrumAnimates() && !anim.idle()
}

func spectrumBarWidth(column, columns, barCells int) int {
	return (column+1)*barCells/columns - column*barCells/columns
}

func (m Model) spectrumColumnAt(x int) (int, bool) {
	columns := min(player.SpectrumBands, (m.width-3)/2)
	chartWidth := m.width - 4
	if columns <= 0 || x < 2 || x >= 2+chartWidth {
		return 0, false
	}
	barCells := chartWidth - columns + 1
	relative, cursor := x-2, 0
	for column := range columns {
		span := spectrumBarWidth(column, columns, barCells)
		if column < columns-1 {
			span++
		}
		if relative < cursor+span {
			return column, true
		}
		cursor += span
	}
	return 0, false
}

func (m Model) spectrumRows(width, height int) []string {
	state := "实时 · V 隐藏"
	if m.paused {
		state = "暂停 · V 隐藏"
	}
	columns := min(player.SpectrumBands, (width-3)/2)
	chartWidth, left := width-4, 2
	barCells := chartWidth - columns + 1
	levels, peaks := make([]float64, columns), make([]float64, columns)
	source := m.spectrum.Levels
	if len(m.spectrumAnim.levels) == player.SpectrumBands {
		source = m.spectrumAnim.levels
	}
	if !m.paused && len(source) == player.SpectrumBands && len(m.spectrum.Peaks) == player.SpectrumBands {
		for column := range columns {
			start, end := column*player.SpectrumBands/columns, (column+1)*player.SpectrumBands/columns
			for index := start; index < end; index++ {
				levels[column] = max(levels[column], source[index])
				peaks[column] = max(peaks[column], m.spectrum.Peaks[index])
			}
		}
	}
	boosts := make([]float64, columns)
	if m.spectrumAnim.rippleAge >= 0 {
		progress := float64(m.spectrumAnim.rippleAge) / float64(spectrumRippleTicks)
		radius := progress * float64(columns) * 1.15
		sigma := 2.8 + 2.2*progress
		center := max(0, min(columns-1, m.spectrumAnim.rippleCol))
		for column := range columns {
			delta := math.Abs(float64(column-center)) - radius
			boosts[column] = math.Exp(-delta*delta/(2*sigma*sigma)) * (1 - 0.6*progress)
		}
	}
	hovered := -1
	if m.spectrumAnim.hover >= 0 && m.spectrumAnim.hover < columns {
		hovered = m.spectrumAnim.hover
	}
	detail := ""
	if hovered >= 0 {
		start, end := hovered*player.SpectrumBands/columns, (hovered+1)*player.SpectrumBands/columns
		band := min(player.SpectrumBands-1, (start+end)/2)
		upper := m.spectrum.Upper
		if upper <= 60 {
			upper = 12000
		}
		frequency := 60 * math.Pow(upper/60, float64(band)/float64(player.SpectrumBands-1))
		detail = fmt.Sprintf("  %s · %d%%", formatFrequency(frequency), int(math.Round(levels[hovered]*100)))
	}
	available := width - ansi.StringWidth(state) - 2
	title := "  音频频谱"
	var header string
	if detail != "" {
		detail = ansi.Truncate(detail, max(0, available-ansi.StringWidth(title)), "")
		header = spectrumMuted.Render(cell(title, max(0, available-ansi.StringWidth(detail)))) + spectrumInfo.Render(detail)
	} else {
		header = spectrumMuted.Render(cell(title, available))
	}
	rows := []string{header + spectrumMuted.Render(state+"  ")}
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	bands := make([]int, columns)
	fills := make([]int, columns)
	topRows := make([]int, columns)
	peakRows := make([]int, columns)
	for column := range columns {
		start, end := column*player.SpectrumBands/columns, (column+1)*player.SpectrumBands/columns
		bands[column] = min(player.SpectrumBands-1, (start+end)/2)
		level := min(1, max(0, levels[column]+boosts[column]*0.25))
		fill := min(height*8, max(0, int(level*float64(height*8))))
		fills[column] = fill
		topRows[column] = height - (fill+7)/8
		peakRows[column] = -1
		if peaks[column] > levels[column]+0.05 && peaks[column] > 0 {
			peakRow := height - int(math.Ceil(peaks[column]*float64(height)))
			peakRows[column] = max(0, min(height-1, peakRow))
		}
	}
	pulse := m.spectrumAnim.pulse
	for row := range height {
		var line strings.Builder
		line.WriteString(strings.Repeat(" ", left))
		shadeIndex := (height - row - 1) * 4 / max(1, height-1)
		for column := range columns {
			amount := min(8, max(0, fills[column]-(height-row-1)*8))
			glyph := " "
			var style lipgloss.Style
			styled := false
			hot := hovered == column || boosts[column] > 0.3
			shade := shadeIndex
			if row == topRows[column] {
				shade = max(shade, 3)
			}
			cellShade := spectrumShades[bands[column]][shade]
			switch {
			case peakRows[column] == row:
				glyph = "●"
				if pulse > 0.35 {
					style = spectrumPeak
				} else {
					style = spectrumShades[bands[column]][4].hot
				}
				styled = true
			case amount == 8:
				glyph = "█"
				if hot || pulse > 0.3 && row == topRows[column] {
					style = cellShade.hot
				} else {
					style = cellShade.body
				}
				styled = true
			case amount > 0:
				glyph = string(blocks[amount])
				if hot || pulse > 0.3 && row == topRows[column] {
					style = cellShade.hot
				} else {
					style = cellShade.body
				}
				styled = true
			case hovered == column:
				glyph = "·"
				style = spectrumHover
				styled = true
			case peakRows[column] >= 0 && row > peakRows[column] && row <= min(height-1, peakRows[column]+2) && row < topRows[column]:
				glyph = "·"
				style = spectrumShades[bands[column]][2].dim
				styled = true
			case fills[column] > 0 && row == topRows[column]-1:
				glyph = "·"
				style = spectrumShades[bands[column]][2].dim
				styled = true
			}
			barWidth := spectrumBarWidth(column, columns, barCells)
			text := strings.Repeat(glyph, barWidth)
			if styled {
				line.WriteString(style.Render(text))
			} else {
				line.WriteString(text)
			}
			if column < columns-1 {
				line.WriteByte(' ')
			}
		}
		line.WriteString(strings.Repeat(" ", width-left-chartWidth))
		rows = append(rows, line.String())
	}
	axis := cell("低频", (chartWidth-4)/2) + cell("中频", chartWidth-4-(chartWidth-4)/2) + "高频"
	rows = append(rows, spectrumMuted.Render(strings.Repeat(" ", left)+axis+strings.Repeat(" ", width-left-chartWidth)))
	return rows
}
