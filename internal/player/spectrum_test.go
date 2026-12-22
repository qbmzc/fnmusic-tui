package player

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSpectrumMessage(t *testing.T) {
	data, _ := json.Marshal(SpectrumFrame{Levels: make([]float64, SpectrumBands), Peaks: make([]float64, SpectrumBands)})
	for _, test := range []struct {
		event Event
		valid bool
	}{
		{Event{Event: "client-message", Args: []string{"fnmusic-spectrum", string(data)}}, true},
		{Event{Event: "client-message", Args: []string{"fnmusic-spectrum", "not json"}}, false},
		{Event{Event: "client-message", Args: []string{"fnmusic-spectrum", "[1]"}}, false},
		{Event{Event: "client-message", Args: []string{"other", "[]"}}, false},
	} {
		_, ok := test.event.Spectrum()
		if ok != test.valid {
			t.Fatal("invalid spectrum payload was accepted")
		}
	}
}

func TestRealMPVSpectrumTracksAudioFrequency(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	engine, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err := engine.Command("set_property", "volume", 0); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		frequency, channels, peak int
	}{{120, 2, 16}, {6000, 2, 103}, {120, 1, 16}, {120, 6, 16}} {
		t.Run(fmt.Sprintf("%dHz-%dch", test.frequency, test.channels), func(t *testing.T) {
			const rate = 44100
			data := make([]byte, 44+rate*2*test.channels*2)
			copy(data, silentWAV()[:44])
			binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
			binary.LittleEndian.PutUint16(data[22:], uint16(test.channels))
			binary.LittleEndian.PutUint32(data[24:], rate)
			binary.LittleEndian.PutUint32(data[28:], uint32(rate*2*test.channels))
			binary.LittleEndian.PutUint16(data[32:], uint16(2*test.channels))
			binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
			for sample := range rate * 2 {
				value := int16(10000 * math.Sin(2*math.Pi*float64(test.frequency)*float64(sample)/rate))
				for channel := range test.channels {
					binary.LittleEndian.PutUint16(data[44+(sample*test.channels+channel)*2:], uint16(value))
				}
			}
			file := filepath.Join(t.TempDir(), "tone.wav")
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := engine.Play(file, nil, 0); err != nil {
				t.Fatal(err)
			}
			timer := time.NewTimer(4 * time.Second)
			defer timer.Stop()
			loaded := false
			var last []float64
			for {
				select {
				case event, open := <-engine.Events:
					if !open {
						t.Fatal("mpv exited")
					}
					if event.Event == "file-loaded" {
						loaded = true
					}
					frame, ok := event.Spectrum()
					if !loaded || !ok {
						continue
					}
					if frame.Upper < 60 || frame.Upper > 12000 {
						t.Fatalf("unexpected spectrum upper frequency %v", frame.Upper)
					}
					last = frame.Levels
					peak, maximum := 0, 0.0
					for index, level := range frame.Levels {
						if frame.Peaks[index] < level {
							t.Fatal("peak fell below the current audio level")
						}
						if level > maximum {
							peak, maximum = index, level
						}
					}
					if maximum > 0.2 && peak == test.peak {
						return
					}
				case <-timer.C:
					t.Fatalf("%d Hz tone did not produce peak band %d: %v", test.frequency, test.peak, last)
				}
			}
		})
	}
	if err := engine.Command("set_property", "pause", true); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	cleared := false
	for !cleared {
		select {
		case event := <-engine.Events:
			frame, ok := event.Spectrum()
			if !ok {
				continue
			}
			cleared = true
			for _, level := range frame.Levels {
				if level != 0 {
					cleared = false
				}
			}
		case <-timer.C:
			t.Fatal("paused spectrum did not clear")
		}
	}
	if err := json.NewEncoder(engine.events).Encode(map[string]any{"command": []any{"observe_property", 10, "af"}}); err != nil {
		t.Fatal(err)
	}
	if err := engine.Command("script-message", "fnmusic-spectrum-toggle"); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-engine.Events:
			if event.Name == "af" && string(event.Data) == "[]" {
				return
			}
		case <-timer.C:
			t.Fatal("spectrum toggle did not remove its audio filter")
		}
	}
}
