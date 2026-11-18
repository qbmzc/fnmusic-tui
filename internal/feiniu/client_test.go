package feiniu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginAndSearch(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case prefix + "/user/password-login":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			expected := strings.Join([]string{"ba7816bf", "8f01cfea", "414140de", "5dae2223", "b00361a3", "96177a9c", "b410ff61", "f20015ad"}, "")
			if body["password"] != expected || body["deviceId"] != "device" {
				t.Error("unexpected login payload")
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"userToken":"example-token"}}`))
		case prefix + "/search/track":
			if r.URL.Query().Get("q") != "晚风 & 海" || r.URL.Query().Get("page") != "2" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			cookie, err := r.Cookie("music-token")
			if err != nil || cookie.Value != "example-token" {
				t.Error("missing auth")
			}
			_, _ = w.Write([]byte(`{"code":"0","data":{"total":"51","list":[{"guid":"a","title":"晚风","duration":"272000","artists":[{"name":"北屿"}],"audioSpec":{"sampleRate":"96000","bitDepth":24,"format":"flac"}}]}}`))
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	defer s.Close()
	c, err := New(s.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	token, err := c.Login(context.Background(), "user", "abc", "device")
	if err != nil {
		t.Fatal(err)
	}
	c.token = token
	p, err := c.Tracks(context.Background(), "晚风 & 海", 2, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.List) != 1 || p.List[0].Duration != 272000 || p.List[0].Artist() != "北屿" || p.Total != 51 {
		t.Fatalf("unexpected page: %+v", p)
	}
}
func TestStreamRedirectCredentials(t *testing.T) {
	for _, cross := range []bool{false, true} {
		t.Run(map[bool]string{false: "same-origin", true: "cross-origin-chain"}[cross], func(t *testing.T) {
			cookie := ""
			cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/first" {
					http.Redirect(w, r, "/final", 302)
					return
				}
				cookie = r.Header.Get("Cookie")
				w.WriteHeader(206)
			}))
			defer cdn.Close()
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, prefix) {
					target := "/final"
					if cross {
						target = cdn.URL + "/first"
					}
					http.Redirect(w, r, target, 302)
					return
				}
				cookie = r.Header.Get("Cookie")
				w.WriteHeader(206)
			}))
			defer s.Close()
			c, _ := New(s.URL, "private-token")
			address, headers, err := c.Stream(context.Background(), "a&b")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(address, "/final") {
				t.Fatal(address)
			}
			if cross && (cookie != "" || len(headers) != 0) {
				t.Fatal("credentials leaked to CDN")
			}
			if !cross && (!strings.Contains(cookie, "private-token") || headers["Cookie"] != cookie) {
				t.Fatal("same-origin credentials lost")
			}
		})
	}
}
func TestErrors(t *testing.T) {
	for _, body := range []string{`{"code":1,"msg":"INVALID TOKEN"}`, `not json`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		c, _ := New(s.URL, "token")
		_, err := c.Tracks(context.Background(), "", 1, 50)
		s.Close()
		if err == nil {
			t.Fatal("expected error")
		}
	}
}
