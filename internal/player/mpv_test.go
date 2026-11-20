package player

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRealMPV(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("set FEINIU_MPV_TEST=1 to test installed mpv")
	}
	p, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// A silent PCM WAV exercises the real demuxer and IPC without audible output.
	data := make([]byte, 44+16000*4)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 8000)
	binary.LittleEndian.PutUint32(data[28:], 16000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	file := filepath.Join(t.TempDir(), "silence.wav")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(file, nil, 1.5); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-p.Events:
			var position float64
			if event.Name == "time-pos" && json.Unmarshal(event.Data, &position) == nil && position > 0 {
				if position < 1.5 || position > 2.25 {
					t.Fatalf("mpv started at %.3f, want about 1.5", position)
				}
				if err := p.Command("set_property", "pause", true); err != nil {
					t.Fatal(err)
				}
				if err := p.Command("seek", 1, "absolute"); err != nil {
					t.Fatal(err)
				}
				if err := p.Command("set_property", "volume", 50); err != nil {
					t.Fatal(err)
				}
				if err := p.Play(file, nil, 0); err != nil {
					t.Fatal(err)
				}
				for {
					select {
					case event := <-p.Events:
						var position float64
						if event.Name == "time-pos" && json.Unmarshal(event.Data, &position) == nil && position > 0 && position < 0.5 {
							return
						}
						if event.Event == "file-loaded" {
							if err := p.Command("set_property", "pause", false); err != nil {
								t.Fatal(err)
							}
						}
					case <-deadline:
						t.Fatal("normal playback did not restart from the beginning")
					}
				}
			}
		case <-deadline:
			t.Fatal("real mpv did not load WAV")
		}
	}
}

func TestMacMediaKeyBindings(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires macOS and installed mpv")
	}
	p, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	wait := func(match func(Event) bool) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event, ok := <-p.Events:
				if !ok {
					t.Fatal("mpv exited without sending the expected event")
				}
				if match(event) {
					return
				}
			case <-timer.C:
				t.Fatal("no matching event from mpv")
			}
		}
	}
	wait(func(e Event) bool { return e.Name == "pause" && string(e.Data) == "false" })

	for _, step := range []struct {
		key    string
		offset int
	}{{"NEXT", 1}, {"PREV", -1}} {
		if err := p.Command("keypress", step.key); err != nil {
			t.Fatal(err)
		}
		wait(func(e Event) bool { return e.MediaSkip() == step.offset })
	}
	for _, step := range []struct{ key, paused string }{
		{"PAUSEONLY", "true"}, {"PLAYONLY", "false"}, {"PLAY", "true"}, {"PLAY", "false"},
	} {
		if err := p.Command("keypress", step.key); err != nil {
			t.Fatal(err)
		}
		wait(func(e Event) bool { return e.Name == "pause" && string(e.Data) == step.paused })
	}
}
