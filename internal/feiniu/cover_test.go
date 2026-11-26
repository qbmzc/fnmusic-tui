package feiniu

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCoverRequestAndRedirectCredentials(t *testing.T) {
	data := []byte("image response")
	cdn := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Cookie") != "" {
			t.Error("cover redirect leaked credentials")
		}
		writer.Write(data)
	}))
	defer cdn.Close()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie("music-token")
		if err != nil || cookie.Value != "test-token" {
			t.Error("cover request lost authentication")
		}
		if request.Method != "GET" || request.URL.Path != prefix+"/static/cover" || request.URL.Query().Get("coverId") != "album_a&b" || request.URL.Query().Get("size") != "512" {
			t.Error("incorrect cover request")
		}
		http.Redirect(writer, request, cdn.URL, http.StatusFound)
	}))
	defer server.Close()
	client, _ := New(server.URL, "test-token")
	got, err := client.Cover(context.Background(), "album_a&b")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("cover: %q, %v", got, err)
	}
}

func TestTrackCoverMapping(t *testing.T) {
	var track Track
	err := json.Unmarshal([]byte(`{"coverId":"track-cover","album":{"name":"Album","coverId":"album-cover"}}`), &track)
	if err != nil || track.CoverID != "track-cover" || track.Album.CoverID != "album-cover" {
		t.Fatalf("cover fields not mapped: %+v, %v", track, err)
	}
	var empty Track
	if err := json.Unmarshal([]byte(`{"coverId":null,"album":{"coverId":null}}`), &empty); err != nil || empty.CoverID != "" || empty.Album.CoverID != "" {
		t.Fatalf("missing cover should remain empty: %+v, %v", empty, err)
	}
}
