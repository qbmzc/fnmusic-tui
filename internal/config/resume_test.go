package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fnmusic-tui/internal/feiniu"
)

func TestResumePersistsForTheSameAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fnmusic-tui", "session.json")
	account := Config{Server: "https://nas.example.test", Username: "listener", Token: "test-token"}
	point := ResumePoint{Track: feiniu.Track{GUID: "song-1", Title: "晚风"}, Seconds: 73.5}
	if err := SaveResume(path, account, point); err != nil {
		t.Fatal(err)
	}
	account.Token = "refreshed-token"
	saved, err := LoadResume(path, account)
	if err != nil || saved.Track.GUID != point.Track.GUID || saved.Seconds != point.Seconds {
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
