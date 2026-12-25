package ui

import (
	"math"
	"math/rand/v2"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/config"
)

func (m Model) WithVisualMode(mode config.VisualMode) Model {
	m.visualMode = mode
	m.snowIdle = mode != config.Snow
	return m
}

func (m Model) VisualMode() config.VisualMode { return m.visualMode }

func (m Model) nextVisualMode() (tea.Model, tea.Cmd) {
	if m.visualMode == config.Snow {
		m.visualMode, m.status = config.Off, "飘雪已关闭"
		return m, nil
	}
	m.visualMode, m.status = config.Snow, "飘雪已开启"
	if !m.snowIdle {
		return m, nil // The tick from before the quick off/on is still pending.
	}
	m.snowIdle = false
	return m, snowTick()
}

type snowTickMsg struct{}

func snowTick() tea.Cmd {
	return tea.Tick(160*time.Millisecond, func(time.Time) tea.Msg { return snowTickMsg{} })
}

func renderSnow(content string, width, height, frame int) string {
	rows := strings.Split(content, "\n")
	flakes := [...]string{"❄", "*", "·"}
	// Keep each flake on the same path across unrelated UI redraws.
	rng := rand.New(rand.NewPCG(1, 2))
	positions := make(map[int]string)
	for i := 0; i < min(35, max(15, width*height/100)); i++ {
		layer := i % len(flakes)
		step := frame/(2+layer) + rng.IntN(height)
		y := step % height
		drift := int(2 * math.Sin(float64(frame)/10+float64(i)))
		x := (rng.IntN(width) + step/height*43 + drift + width) % width
		positions[y*width+x] = flakes[layer]
	}
	for y, row := range rows[2 : 2+height] {
		var out strings.Builder
		var state byte
		x, start := 0, 0
		for pos := 0; pos < len(row); {
			seq, w, n, next := ansi.DecodeSequence(row[pos:], state, nil)
			if seq == " " && pos > 0 && pos+1 < len(row) && row[pos-1] == ' ' && row[pos+1] == ' ' {
				if flake := positions[y*width+x]; flake != "" {
					out.WriteString(row[start:pos])
					out.WriteString(flake)
					start = pos + n
				}
			}
			x, state, pos = x+w, next, pos+n
		}
		if start > 0 {
			out.WriteString(row[start:])
			rows[y+2] = out.String()
		}
	}
	return strings.Join(rows, "\n")
}
