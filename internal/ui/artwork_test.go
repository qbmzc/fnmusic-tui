package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"fnmusic-tui/internal/feiniu"
)

func TestCoverSelection(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS now playing artwork")
	}
	requested := ""
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = request.URL.Query().Get("coverId")
		writer.Write([]byte("image"))
	}))
	defer server.Close()
	api, _ := feiniu.New(server.URL, "test")
	model := New(api, nil, false)
	for _, test := range []struct{ trackCover, albumCover, want string }{
		{"track", "album", "track"}, {"", "album", "album"}, {"", "", ""},
	} {
		track := feiniu.Track{GUID: "song", CoverID: test.trackCover, Album: feiniu.Named{CoverID: test.albumCover}}
		command := model.loadCover(track)
		if test.want == "" {
			if command != nil {
				t.Fatal("missing cover should not trigger a download")
			}
			continue
		}
		message := command().(coverMsg)
		if message.err != nil || message.guid != "song" || requested != test.want || string(message.data) != "image" {
			t.Fatalf("incorrect cover selection: %+v, requested %q", message, requested)
		}
	}
}

func TestCoverResultKeepsPlaybackAndRejectsOldTrack(t *testing.T) {
	model := New(nil, nil, false)
	model.queue, model.current, model.position = DemoTracks()[:1], 0, 12
	for _, message := range []coverMsg{
		{guid: "previous-song", data: []byte("old cover")},
		{guid: "0", err: errors.New("cover not found")},
	} {
		result, command := model.Update(message)
		updated := result.(Model)
		if command != nil || updated.current != model.current || updated.position != 12 || updated.status != model.status {
			t.Fatal("failed or stale artwork changed playback")
		}
	}
	model.busy = true
	_, command := model.Update(coverMsg{guid: "0", data: []byte("old cover")})
	if command != nil {
		t.Fatal("old artwork must not attach while opening a new track")
	}
}
