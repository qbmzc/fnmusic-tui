package ui

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func TestFollowPlaybackScrollsToCurrentTrack(t *testing.T) {
	m := New(nil, nil, false)
	m.loading, m.width, m.height = false, 80, 18
	m.queuePage = playbackPage{source: m.trackSource(), number: 1, total: 8}
	m.queue, m.current = DemoTracks(), 7
	m.tracks = slices.Clone(m.queue)
	m.followPlayback()
	view := ansi.Strip(m.View().Content)
	if m.cursor != 7 || !strings.Contains(view, ">08 ") || !strings.Contains(view, "银河漫游") {
		t.Fatal("currently playing track did not move into view")
	}

	m.query, m.cursor = "另一项搜索", 2
	m.followPlayback()
	if m.cursor != 2 {
		t.Fatal("playing a song must not steal focus from a different source")
	}
}

func TestPlayTrack51FromOriginalSearch(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	engine, err := player.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	waitForAudio := func() {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case event, ok := <-engine.Events:
				if !ok || (event.Event == "end-file" && event.Reason == "error") {
					t.Fatalf("mpv failed to open audio: %+v", event)
				}
				if event.Event == "file-loaded" {
					return
				}
			case <-timeout:
				t.Fatal("mpv did not load streamed audio")
			}
		}
	}

	page1 := make([]feiniu.Track, 50)
	for i := range page1 {
		page1[i] = feiniu.Track{GUID: fmt.Sprint(i + 1), Title: fmt.Sprintf("歌曲 %d", i+1)}
	}
	track51 := feiniu.Track{GUID: "51", Title: "歌曲 51"}
	requests := make(chan string, 12)
	audio := silentWAV()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/music/api/v1/search/track":
			if r.URL.Query().Get("q") != "原始搜索" || r.URL.Query().Get("size") != "50" {
				t.Error("queue request lost its original search parameters")
			}
			page := r.URL.Query().Get("page")
			requests <- "page:" + page
			list := []feiniu.Track{track51}
			if page == "1" {
				list = page1
			}
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": feiniu.Page{List: list, Total: 51}})
		case "/music/api/v1/track/stream":
			guid := r.URL.Query().Get("guid")
			if r.Header.Get("Range") == "bytes=0-0" {
				requests <- "probe:" + guid
			}
			http.ServeContent(w, r, "track.wav", time.Time{}, bytes.NewReader(audio))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api, err := feiniu.New(server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	m := New(api, engine, false)
	m.loading, m.query = false, "原始搜索"
	m.queuePage = playbackPage{source: m.trackSource(), number: 1, total: 51}
	m.queue, m.current = page1, 49
	m.tracks = slices.Clone(page1)
	m.total, m.cursor = 51, 49

	next, command := m.Update(eventMsg{event: player.Event{Event: "end-file", Reason: "eof"}, open: true})
	m = next.(Model)
	if !m.busy || m.page != 1 || m.current != 49 {
		t.Fatal("should load the next page while retaining the current track")
	}
	batch, ok := command().(tea.BatchMsg)
	if !ok {
		t.Fatal("expected page load and event subscription")
	}
	result := batch[0]().(playedMsg)
	if result.err != nil {
		t.Fatal(result.err)
	}
	waitForAudio()
	if page, probe := <-requests, <-requests; page != "page:2" || probe != "probe:51" {
		t.Fatalf("expected page 2 and track 51, got %q and %q", page, probe)
	}
	next, _ = m.Update(result)
	m = next.(Model)
	if m.page != 2 || m.current != 0 || m.cursor != 0 || m.queue[0].GUID != "51" || m.tracks[0].GUID != "51" {
		t.Fatal("next page, playback track and selected row should agree")
	}

	next, _ = m.Update(eventMsg{event: player.Event{Event: "end-file", Reason: "eof"}, open: true})
	m = next.(Model)
	if m.busy || m.status != "当前队列已播放完毕" {
		t.Fatal("last page should stop after its last track")
	}

	m.query, m.page, m.total, m.cursor = "正在浏览的另一项搜索", 1, 8, 2
	m.tracks = DemoTracks()
	next, command = m.Update(tea.KeyPressMsg{Code: 'p'})
	m = next.(Model)
	if command == nil {
		t.Fatal("previous track should cross back to page 1")
	}
	result = command().(playedMsg)
	if result.err != nil {
		t.Fatal(result.err)
	}
	waitForAudio()
	if page, probe := <-requests, <-requests; page != "page:1" || probe != "probe:50" {
		t.Fatalf("expected page 1 and track 50, got %q and %q", page, probe)
	}
	next, _ = m.Update(result)
	m = next.(Model)
	if m.queue[m.current].GUID != "50" || m.cursor != 2 || m.query != "正在浏览的另一项搜索" {
		t.Fatal("playback must follow the original source without changing the current browser")
	}
	m.mode = 2
	next, command = m.Update(tea.KeyPressMsg{Code: 'n'})
	m = next.(Model)
	result = command().(playedMsg)
	if result.err != nil {
		t.Fatal(result.err)
	}
	waitForAudio()
	selected := result.queue[result.index].GUID
	if selected == "50" {
		t.Fatal("random playback immediately repeated the current track")
	}
	if result.page.number == 2 {
		if requested := <-requests; requested != "page:2" {
			t.Fatalf("unexpected random source request: %q", requested)
		}
	}
	if requested := <-requests; requested != "probe:"+selected {
		t.Fatalf("mpv opened %q instead of random selection %q", requested, selected)
	}
}

func silentWAV() []byte {
	const dataSize = 16000 * 2
	wav := make([]byte, 44+dataSize)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 8000)
	binary.LittleEndian.PutUint32(wav[28:], 16000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], dataSize)
	return wav
}
