package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestRealMPVCuePlayback(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	audio := silentWAV()
	const second = `{"guid":"two","album":{"guid":"album"},"isCue":true,"trackNo":2,"duration":800,"audioSpec":{"path":"/disc.wav"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/music/api/v1/search/track":
			w.Write([]byte(`{"code":0,"data":{"total":1,"list":[` + second + `]}}`))
		case "/music/api/v1/track/album-detail/list":
			w.Write([]byte(`{"code":0,"data":{"total":2,"list":[
				{"guid":"one","isCue":true,"trackNo":1,"duration":700,"audioSpec":{"path":"/disc.wav"}},` + second + `]}}`))
		case "/music/api/v1/track/stream":
			if r.URL.Query().Get("guid") != "two" || r.Header.Get("Cookie") != "music-token=test" {
				t.Error("wrong track or missing credentials")
			}
			http.ServeContent(w, r, "disc.wav", time.Time{}, bytes.NewReader(audio))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	ctx := context.Background()
	page, err := api.Tracks(ctx, "two", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := player.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	m := New(api, engine, false)
	played := m.openTrack(ctx, page.List, playbackPage{}, 0, 0.2)
	if played.err != nil {
		t.Fatal(played.err)
	}
	var duration, position float64
	timer := time.After(4 * time.Second)
	for {
		select {
		case event := <-engine.Events:
			switch event.Name {
			case "duration":
				if json.Unmarshal(event.Data, &duration) == nil && duration != 0 && duration != 0.8 {
					t.Fatalf("mpv duration = %v, want 0.8s", duration)
				}
			case "time-pos":
				if position == 0 {
					json.Unmarshal(event.Data, &position)
				}
			}
			if event.Event == "end-file" {
				if event.Reason != "eof" || duration != 0.8 || position < 0.19 || position > 0.45 {
					t.Fatalf("end=%s duration=%v resume=%v", event.Reason, duration, position)
				}
				return
			}
		case <-timer:
			t.Fatal("mpv did not finish the CUE track")
		}
	}
}
