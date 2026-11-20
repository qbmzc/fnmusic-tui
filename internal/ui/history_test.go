package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestPlaybackHistoryReportsOnceAndLoadsRecentTracks(t *testing.T) {
	var reports atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("music-token"); err != nil || cookie.Value != "test-session" {
			t.Error("session cookie missing")
		}
		switch r.URL.Path {
		case "/music/api/v1/event/report":
			var payload struct {
				Events []struct {
					Type    string            `json:"eventType"`
					At      int64             `json:"occurredAt"`
					Payload map[string]string `json:"payload"`
				} `json:"events"`
			}
			err := json.NewDecoder(r.Body).Decode(&payload)
			if r.Method != http.MethodPost || err != nil || len(payload.Events) != 1 {
				t.Error("invalid playback report")
			} else {
				event := payload.Events[0]
				if event.Type != "track_play" || event.Payload["trackGUID"] != "song-1" ||
					time.Since(time.UnixMilli(event.At)).Abs() > time.Minute {
					t.Errorf("unexpected playback event: %+v", event)
				}
			}
			reports.Add(1)
			io.WriteString(w, `{"code":0}`)
		case "/music/api/v1/play-history/list":
			if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("size") != "50" {
				t.Error("unexpected history pagination")
			}
			io.WriteString(w, `{"code":0,"data":{"total":1,"list":[{"guid":"song-1","title":"晚风"}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api, err := feiniu.New(server.URL, "test-session")
	if err != nil {
		t.Fatal(err)
	}

	m := New(api, nil, false)
	m.loading = false
	queue := []feiniu.Track{{GUID: "song-1", Title: "晚风"}}
	next, _ := m.Update(playedMsg{index: 0, queue: queue})
	m = next.(Model)

	for _, progress := range []float64{0, 0.2, 0.4} {
		event := player.Event{Event: "property-change", Name: "time-pos", Data: json.RawMessage(fmt.Sprint(progress))}
		next, cmd := m.Update(eventMsg{event: event, open: true})
		m = next.(Model)
		// Supply the normal event subscription a closed stream so its command returns.
		m.engine = &player.MPV{Events: make(chan player.Event)}
		close(m.engine.Events)
		if progress == 0 {
			if !m.recordPlayback || reports.Load() != 0 {
				t.Fatal("loading a file should not report playback")
			}
			continue
		}
		switch result := cmd().(type) {
		case tea.BatchMsg:
			for _, job := range result {
				if result, ok := job().(historyMsg); ok && result.err != nil {
					t.Fatal(result.err)
				}
			}
		case eventMsg:
		default:
			t.Fatalf("unexpected playback command: %T", result)
		}
	}
	if reports.Load() != 1 {
		t.Fatalf("expected one playback report, got %d", reports.Load())
	}

	next, cmd := m.Update(tea.KeyPressMsg{Code: '4'})
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.library != recentSongs || len(m.tracks) != 1 || m.tracks[0].GUID != "song-1" || m.queue[0].GUID != "song-1" {
		t.Fatal("recent playback did not load without disturbing playback")
	}
}
