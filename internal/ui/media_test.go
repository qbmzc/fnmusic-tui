package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestMediaButtonsUseActiveQueueWhileSearching(t *testing.T) {
	requested := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested <- r.URL.Query().Get("guid")
		http.NotFound(w, r)
	}))
	defer server.Close()

	api, err := feiniu.New(server.URL, "test-session")
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan player.Event)
	close(events)

	for _, tc := range []struct {
		button string
		index  int
		want   string
	}{
		{"next", 1, "2"},
		{"previous", 1, "0"},
		{"previous", 0, ""},
		{"next", 2, ""},
	} {
		t.Run(tc.button+tc.want, func(t *testing.T) {
			m := New(api, &player.MPV{Events: events}, false)
			m.queue, m.current = DemoTracks()[:3], tc.index
			m.tracks, m.searching = DemoTracks()[3:], true
			updated, cmd := m.Update(eventMsg{
				event: player.Event{Event: "client-message", Args: []string{"feiniu-media", tc.button}},
				open:  true,
			})
			if got := updated.(Model).busy; got != (tc.want != "") {
				t.Fatalf("unexpected switching state: %t", got)
			}
			if tc.want == "" {
				return
			}
			batch, ok := cmd().(tea.BatchMsg)
			if !ok {
				t.Fatal("media skip should play a song and keep listening for events")
			}
			for _, command := range batch {
				command()
			}
			select {
			case guid := <-requested:
				if guid != tc.want {
					t.Fatalf("requested song %q, want %q from active queue", guid, tc.want)
				}
			default:
				t.Fatal("no stream request was sent")
			}
		})
	}
}
