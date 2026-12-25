package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "session.json")
	c := Config{Server: "https://example.test", Token: "test-only", PlaybackMode: 2, VisualMode: Off}
	if err := c.EnsureDeviceID(); err != nil {
		t.Fatal(err)
	}
	first := c.DeviceID
	_ = c.EnsureDeviceID()
	if first != c.DeviceID || len(first) != 32 {
		t.Fatal("device ID must be stable")
	}
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved != c {
		t.Fatal("session changed")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("session must be private")
	}
}

func TestPlaybackModeCompatibility(t *testing.T) {
	for _, data := range []string{`{"token":"test"}`, `{"playbackMode":-1}`, `{"playbackMode":3,"visualMode":99}`} {
		path := filepath.Join(t.TempDir(), "session.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		account, err := Load(path)
		if err != nil || account.PlaybackMode != 0 || account.VisualMode != Snow {
			t.Fatalf("legacy or unknown mode should default to sequential: %+v, %v", account, err)
		}
	}
}
