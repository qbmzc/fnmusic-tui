package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fnmusic-tui/internal/feiniu"
)

func TestResumePersistsForTheSameAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fnmusic-tui", "session.json")
	account := Config{Server: "https://nas.example.test", Username: "listener", Token: "test-token"}
	track := feiniu.Track{GUID: "song-1", Title: "晚风"}
	point := ResumePoint{
		Track: track, Seconds: 73.5,
		Queue:  []feiniu.Track{track, {GUID: "song-2", Title: "下一首"}},
		Source: ResumeSource{Library: 4, PlaylistGUID: "night", Page: 2, Total: 52},
	}
	if err := SaveResume(path, account, point); err != nil {
		t.Fatal(err)
	}
	account.Token = "refreshed-token"
	saved, err := LoadResume(path, account)
	if err != nil || !reflect.DeepEqual(saved, point) {
		t.Fatalf("resume was not restored: %+v, %v", saved, err)
	}
	other, err := LoadResume(path, Config{Server: account.Server, Username: "other"})
	if err != nil || other.Available() {
		t.Fatal("resume from another account must be hidden")
	}
	resumePath := filepath.Join(filepath.Dir(path), "resume.json")
	raw, err := os.ReadFile(resumePath)
	if err != nil || strings.Contains(string(raw), "test-token") || strings.Contains(string(raw), "\"token\"") {
		t.Fatal("resume file should contain playback information and no credentials")
	}
	info, err := os.Stat(resumePath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("resume file must be private")
	}

	if err := SaveResume(path, account, ResumePoint{}); err != nil {
		t.Fatal(err)
	}
	saved, err = LoadResume(path, account)
	if err != nil || saved.Available() {
		t.Fatal("finished track must no longer be resumable")
	}
}

func TestLegacyResumeWithoutQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	raw := `{"server":"https://nas.example.test","username":"listener","point":{"track":{"guid":"song-1"},"seconds":25.5}}`
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "resume.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	point, err := LoadResume(path, Config{Server: "https://nas.example.test", Username: "listener"})
	if err != nil || !point.Available() || point.Seconds != 25.5 || len(point.Queue) != 0 {
		t.Fatalf("legacy resume should remain readable: %+v, %v", point, err)
	}
}
