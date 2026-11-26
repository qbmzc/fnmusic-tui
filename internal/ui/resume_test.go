package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"fnmusic-tui/internal/config"
	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestResumeRestoresQueueAndOriginalSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("guid") != "3" {
			t.Error("resume opened a different song")
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	for _, source := range []trackSource{
		{view: allSongs}, {view: allSongs, query: "原始搜索"}, {view: favoriteSongs}, {view: recentSongs}, {view: playlistSongs, playlistGUID: "night"},
	} {
		t.Run(fmt.Sprint(source), func(t *testing.T) {
			model := New(nil, nil, false)
			model.queue, model.current = DemoTracks(), 3
			model.queuePage = playbackPage{source: source, number: 2, total: 58}
			updated, _ := model.Update(eventMsg{event: player.Event{Event: "property-change", Name: "time-pos", Data: json.RawMessage("25.25")}, open: true})
			point, _ := updated.(Model).ResumePoint()
			path := filepath.Join(t.TempDir(), "session.json")
			account := config.Config{Server: server.URL, Username: "test"}
			if err := config.SaveResume(path, account, point); err != nil {
				t.Fatal(err)
			}
			point, err := config.LoadResume(path, account)
			if err != nil {
				t.Fatal(err)
			}
			restarted := New(api, nil, false).WithResume(point)
			_, command := restarted.Update(tea.KeyPressMsg{Code: 'c'})
			if command == nil {
				t.Fatal("resume did not open the saved queue")
			}
			played := command().(playedMsg)
			if played.index != 3 || !reflect.DeepEqual(played.queue, model.queue) || played.page != model.queuePage || point.Seconds != 25.25 {
				t.Fatalf("resume lost queue context: %+v", played)
			}
		})
	}
}

func TestLegacySingleTrackResumeRebuildsLibraryQueue(t *testing.T) {
	for _, hasQueue := range []bool{false, true} {
		t.Run(fmt.Sprint(hasQueue), func(t *testing.T) {
			var requested []int
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/music/api/v1/track/stream" {
					if request.URL.Query().Get("guid") != "saved-song" {
						t.Error("recovery opened the wrong song")
					}
					http.NotFound(writer, request)
					return
				}
				var page int
				fmt.Sscan(request.URL.Query().Get("page"), &page)
				requested = append(requested, page)
				tracks := make([]feiniu.Track, 50)
				if page == 2 {
					tracks = []feiniu.Track{{GUID: "saved-song"}, {GUID: "next-song"}}
				}
				json.NewEncoder(writer).Encode(map[string]any{"code": 0, "data": feiniu.Page{List: tracks, Total: 52}})
			}))
			defer server.Close()
			api, _ := feiniu.New(server.URL, "test")
			point := config.ResumePoint{Track: feiniu.Track{GUID: "saved-song"}, Seconds: 25}
			if hasQueue {
				point.Queue = []feiniu.Track{point.Track}
			}
			model := New(api, nil, false).WithResume(point).WithPlaybackMode(2)
			result, command := model.Update(tea.KeyPressMsg{Code: 'c'})
			if !result.(Model).busy || command == nil {
				t.Fatal("legacy recovery did not start")
			}
			played := command().(playedMsg)
			if len(played.queue) != 2 || played.index != 0 || played.page.number != 2 || played.page.total != 52 || !reflect.DeepEqual(requested, []int{1, 2}) {
				t.Fatalf("legacy single-track queue was not rebuilt: %+v, requests=%v", played, requested)
			}
		})
	}
}

func TestRealMPVResumesThenContinuesSequentialAndRandom(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	page := make([]feiniu.Track, 50)
	for index := range page {
		page[index] = feiniu.Track{GUID: fmt.Sprint(index + 1)}
	}
	track51 := feiniu.Track{GUID: "51"}
	audio := silentWAV()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/music/api/v1/search/track":
			if request.URL.Query().Get("q") != "原始搜索" {
				t.Error("resumed playback lost its search source")
			}
			tracks := page
			if request.URL.Query().Get("page") == "2" {
				tracks = []feiniu.Track{track51}
			}
			json.NewEncoder(writer).Encode(map[string]any{"code": 0, "data": feiniu.Page{List: tracks, Total: 51}})
		case "/music/api/v1/track/stream":
			http.ServeContent(writer, request, "silence.wav", time.Time{}, bytes.NewReader(audio))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	before := New(nil, nil, false)
	before.queue, before.current = page, 49
	before.queuePage = playbackPage{source: trackSource{query: "原始搜索"}, number: 1, total: 51}
	updated, _ := before.Update(eventMsg{event: player.Event{Event: "property-change", Name: "time-pos", Data: json.RawMessage("0.5")}, open: true})
	point, _ := updated.(Model).ResumePoint()
	path := filepath.Join(t.TempDir(), "session.json")
	account := config.Config{Server: server.URL, Username: "test"}
	if err := config.SaveResume(path, account, point); err != nil {
		t.Fatal(err)
	}
	point, err := config.LoadResume(path, account)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := player.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	model := New(api, engine, false).WithResume(point)
	play := func(message tea.Msg) {
		t.Helper()
		result, command := model.Update(message)
		model = result.(Model)
		if command == nil {
			t.Fatal("resumed queue did not continue playing")
		}
		opened := command()
		if batch, ok := opened.(tea.BatchMsg); ok {
			opened = batch[0]()
		}
		played := opened.(playedMsg)
		if played.err != nil {
			t.Fatal(played.err)
		}
		result, _ = model.Update(played)
		model = result.(Model)
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event := <-engine.Events:
				if event.Event == "file-loaded" {
					return
				}
			case <-timer.C:
				t.Fatal("mpv did not load resumed playback")
			}
		}
	}
	play(tea.KeyPressMsg{Code: 'c'})
	if len(model.queue) != 50 || model.current != 49 || model.queuePage.total != 51 {
		t.Fatal("resume rebuilt a single-track queue")
	}
	play(eventMsg{event: player.Event{Event: "end-file", Reason: "eof"}, open: true})
	if model.queuePage.number != 2 || model.queue[model.current].GUID != "51" {
		t.Fatal("sequential playback did not cross pages after resume")
	}
	model.mode = 2
	play(tea.KeyPressMsg{Code: 'n'})
	if model.queuePage.number != 1 || model.queue[model.current].GUID == "51" {
		t.Fatal("random playback repeated the resumed single track")
	}
}
