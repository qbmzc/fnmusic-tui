package player

import (
	_ "embed"
	"encoding/json"
)

//go:embed spectrum.lua
var spectrumScript string

const SpectrumBands = 120

type SpectrumFrame struct {
	Levels []float64 `json:"levels"`
	Peaks  []float64 `json:"peaks"`
	Upper  float64   `json:"upper,omitempty"`
}

func (event Event) Spectrum() (SpectrumFrame, bool) {
	if event.Event != "client-message" || len(event.Args) != 2 || event.Args[0] != "fnmusic-spectrum" {
		return SpectrumFrame{}, false
	}
	var frame SpectrumFrame
	if err := json.Unmarshal([]byte(event.Args[1]), &frame); err != nil || len(frame.Levels) != SpectrumBands || len(frame.Peaks) != SpectrumBands {
		return SpectrumFrame{}, false
	}
	return frame, true
}
