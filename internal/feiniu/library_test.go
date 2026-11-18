package feiniu

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLibraryRequests(t *testing.T) {
	var writes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("music-token")
		if err != nil || cookie.Value != "test-session" {
			t.Error("session cookie missing")
		}
		var data string
		switch r.URL.Path {
		case prefix + "/playlist/list":
			if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("size") != "50" {
				t.Error("pagination missing")
			}
			data = `"data":{"list":[{"guid":"p&1","name":"夜间漫游","trackCount":"5"}],"total":51}`
		case prefix + "/track/playlist-detail/list":
			if r.URL.Query().Get("playlistGUID") != "p&1" {
				t.Error("incorrect playlist guid")
			}
			data = `"data":{"list":[{"guid":"t&1","title":"晚风","isFavorite":true}],"total":1}`
		case prefix + "/favorite-track/list":
			data = `"data":{"list":[{"guid":"t&1"}],"total":1}`
		case prefix + "/favorite-track/create", prefix + "/favorite-track/delete":
			var body map[string]string
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body["trackGUID"] != "t&1" {
				t.Error("invalid favorite mutation")
			}
			writes = append(writes, r.URL.Path)
			_, _ = io.WriteString(w, `{"code":0}`)
			return
		case prefix + "/lyric/list":
			if r.URL.Query().Get("trackGUID") != "t&1" {
				t.Error("incorrect lyric track guid")
			}
			data = `"data":{"preferred":"b","list":[{"guid":"a","content":"first"},{"guid":"b","content":"preferred"}]}`
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,`+data+`}`)
	}))
	defer server.Close()
	client, _ := New(server.URL, "test-session")
	ctx := context.Background()
	playlists, err := client.Playlists(ctx, 2, 50)
	if err != nil || len(playlists.List) != 1 || playlists.List[0].TrackCount != 5 {
		t.Fatalf("playlists: %+v %v", playlists, err)
	}
	p, err := client.PlaylistTracks(ctx, playlists.List[0].GUID, 1, 50)
	if err != nil || len(p.List) != 1 || !p.List[0].Favorite {
		t.Fatalf("playlist tracks: %+v %v", p, err)
	}
	f, err := client.Favorites(ctx, 1, 50)
	if err != nil || len(f.List) != 1 || !f.List[0].Favorite {
		t.Fatalf("favorites: %+v %v", f, err)
	}
	if err := client.SetFavorite(ctx, p.List[0].GUID, true); err != nil {
		t.Fatal(err)
	}
	if err := client.SetFavorite(ctx, p.List[0].GUID, false); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 2 || writes[0] != prefix+"/favorite-track/create" || writes[1] != prefix+"/favorite-track/delete" {
		t.Fatalf("unexpected mutations: %v", writes)
	}
	lyrics, err := client.Lyrics(ctx, p.List[0].GUID)
	if err != nil || lyrics != "preferred" {
		t.Fatalf("lyrics: %q %v", lyrics, err)
	}
}
