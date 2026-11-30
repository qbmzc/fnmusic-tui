package player

import (
	"os"
	"testing"
	"time"
)

func TestOutputLossPausesOnlyPrivatePlaybackRoute(t *testing.T) {
	headphones := audioOutput{id: 1, private: true, alive: true, jack: true, source: 10}
	speakers := audioOutput{id: 2, alive: true}
	usb := audioOutput{id: 3, private: true, alive: true}
	for _, test := range []struct {
		name              string
		previous, current audioOutput
		pause             bool
	}{
		{"initial discovery", audioOutput{}, headphones, false},
		{"unchanged headphones", headphones, headphones, false},
		{"wired headphones unplugged", headphones, speakers, true},
		{"jack disconnected on same device", headphones, audioOutput{id: 1, private: true, alive: true, source: 10}, true},
		{"output data source switched", headphones, audioOutput{id: 1, private: true, alive: true, jack: true, source: 11}, true},
		{"USB disconnected", usb, speakers, true},
		{"USB device became unavailable", usb, audioOutput{id: 3}, true},
		{"no replacement output", usb, audioOutput{}, true},
		{"headphones reconnected", speakers, headphones, false},
		{"unrelated device notification", speakers, speakers, false},
		{"speaker switch", speakers, audioOutput{id: 4, alive: true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := outputDisconnected(test.previous, test.current); got != test.pause {
				t.Fatalf("pause=%v, want %v", got, test.pause)
			}
		})
	}
}

func TestRealMPVPausesOnOutputLoss(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	engine, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err := engine.pauseForOutputLoss(); err != nil {
		t.Fatal(err)
	}
	paused, notified := false, false
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for !paused || !notified {
		select {
		case event, open := <-engine.Events:
			if !open {
				t.Fatal("mpv exited")
			}
			if event.Name == "pause" && string(event.Data) == "true" {
				paused = true
			}
			if event.Event == "client-message" && len(event.Args) == 1 && event.Args[0] == "fnmusic-output-disconnected" {
				notified = true
			}
		case <-timer.C:
			t.Fatalf("output loss did not pause mpv and notify the UI: paused=%v notified=%v", paused, notified)
		}
	}
}
