package feiniu

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCueOffsetAcrossAlbumsAndFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == prefix+"/track/album-detail/list" && q.Get("albumGUID") == "a&b":
			switch q.Get("page") {
			case "1":
				io.WriteString(w, `{"code":0,"data":{"total":"5","list":[
					{"guid":"third","isCue":true,"trackNo":"3","audioSpec":{"path":"/a & b/cd.flac"}},
					{"guid":"other","isCue":true,"trackNo":1,"duration":9000,"audioSpec":{"path":"/a & b/other.flac"}},
					{"guid":"regular","isCue":false,"trackNo":1,"duration":9000,"audioSpec":{"path":"/a & b/cd.flac"}}]}}`)
			case "2":
				io.WriteString(w, `{"code":0,"data":{"total":5,"list":[
					{"guid":"first","isCue":true,"trackNo":1,"duration":"1234","audioSpec":{"path":"/a & b/cd.flac"}},
					{"guid":"later","isCue":true,"trackNo":4,"duration":8000,"audioSpec":{"path":"/a & b/cd.flac"}}]}}`)
			default:
				t.Error("unexpected page")
			}
		case r.URL.Path == prefix+"/folder-view/list" && q.Get("parentPath") == "/a & b":
			io.WriteString(w, `{"code":0,"data":{"folder":{"tracks":[
				{"isCue":true,"album":{"guid":"a&b"},"audioSpec":{"path":"/a & b/cd.flac"}},
				{"isCue":true,"album":{"guid":"split"},"audioSpec":{"path":"/a & b/cd.flac"}},
				{"isCue":true,"album":{"guid":"unrelated"},"audioSpec":{"path":"/a & b/other.flac"}}]}}}`)
		case r.URL.Path == prefix+"/track/album-detail/list" && q.Get("albumGUID") == "split":
			io.WriteString(w, `{"code":0,"data":{"total":1,"list":[
				{"guid":"second","isCue":true,"trackNo":2,"duration":2001,"audioSpec":{"path":"/a & b/cd.flac"}}]}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, _ := New(server.URL, "test")
	for guid, want := range map[string]time.Duration{"first": 0, "third": 3235 * time.Millisecond} {
		track := Track{GUID: guid, IsCue: true, Duration: 1234, Album: Named{GUID: "a&b"}}
		got, err := client.CueOffset(context.Background(), track)
		if err != nil || got != want {
			t.Errorf("%s offset = %v, %v; want %v", guid, got, err, want)
		}
	}
}
