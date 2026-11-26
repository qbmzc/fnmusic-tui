package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestRandomNextUsesOriginalSourceAcrossPages(t *testing.T) {
	var requestedPage, requestedTrack string
	page := make([]feiniu.Track, 50)
	for index := range page {
		page[index] = feiniu.Track{GUID: fmt.Sprint(index + 1)}
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/music/api/v1/search/track":
			requestedPage = request.URL.Query().Get("page")
			if request.URL.Query().Get("q") != "原播放来源" || request.URL.Query().Get("size") != "50" {
				t.Error("random playback used the browsing source")
			}
			json.NewEncoder(writer).Encode(map[string]any{"code": 0, "data": feiniu.Page{List: page, Total: 51}})
		case "/music/api/v1/track/stream":
			requestedTrack = request.URL.Query().Get("guid")
			http.NotFound(writer, request)
		default:
			t.Errorf("unexpected request: %s", request.URL.Path)
		}
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	for _, message := range []tea.Msg{
		tea.KeyPressMsg{Code: 'n'},
		eventMsg{event: player.Event{Event: "client-message", Args: []string{"feiniu-media", "next"}}, open: true},
		eventMsg{event: player.Event{Event: "end-file", Reason: "eof"}, open: true},
	} {
		requestedPage, requestedTrack = "", ""
		model := New(api, nil, false).WithPlaybackMode(2)
		model.queue, model.current = []feiniu.Track{{GUID: "51"}}, 0
		model.queuePage = playbackPage{source: trackSource{query: "原播放来源"}, number: 2, total: 51}
		model.query, model.cursor, model.loading = "正在浏览另一项搜索", 2, false
		model.tracks = DemoTracks()
		updated, command := model.Update(message)
		if command == nil || !updated.(Model).busy {
			t.Fatalf("random next did not start: %T", message)
		}
		result := command()
		if batch, ok := result.(tea.BatchMsg); ok {
			result = batch[0]()
		}
		played := result.(playedMsg)
		if requestedPage != "1" || requestedTrack == "" || requestedTrack == "51" || played.page.number != 1 || played.queue[played.index].GUID != requestedTrack {
			t.Fatalf("random next did not leave the current page: page=%q track=%q result=%+v", requestedPage, requestedTrack, played)
		}
		if updated.(Model).query != model.query || updated.(Model).cursor != 2 {
			t.Fatal("random playback changed browsing of another source")
		}
	}
}

func TestRandomNextDoesNotRepeatCurrentTrack(t *testing.T) {
	requested := ""
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = request.URL.Query().Get("guid")
		http.NotFound(writer, request)
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	for _, current := range []int{0, 1} {
		model := New(api, nil, false).WithPlaybackMode(2)
		model.queue, model.current = DemoTracks()[:2], current
		_, command := model.Update(tea.KeyPressMsg{Code: 'n'})
		if command == nil {
			t.Fatal("random mode stopped at the page boundary")
		}
		command()
		if requested != model.queue[1-current].GUID {
			t.Fatalf("random mode repeated current track %q", requested)
		}
	}
}

func TestRestoredPlaybackModeAndUpcomingView(t *testing.T) {
	model := New(nil, nil, false).WithPlaybackMode(2)
	model.width, model.height, model.loading = 110, 30, false
	model.queue, model.current = DemoTracks(), 0
	view := ansi.Strip(model.View().Content)
	if model.PlaybackMode() != 2 || !strings.Contains(view, "随机播放") || !strings.Contains(view, "接下来 · 随机选歌") || strings.Contains(view, model.queue[1].Title) {
		t.Fatal("restored random mode still displayed a sequential upcoming list")
	}
	updated, _ := model.Update(tea.KeyPressMsg{Code: 'r'})
	if updated.(Model).PlaybackMode() != 0 {
		t.Fatal("mode switch did not cycle back to sequential")
	}
}
