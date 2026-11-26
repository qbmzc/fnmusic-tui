package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fnmusic-tui/internal/config"
)

func TestLoginHelpExitsWithoutOpeningPlayer(t *testing.T) {
	previous := os.Args
	os.Args = []string{"fnmusic-tui", "login", "--help"}
	t.Cleanup(func() { os.Args = previous })
	if err := run(); err != nil {
		t.Fatal(err)
	}
}

func TestLoginInvalidArgumentsDoNotContinue(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--server", "https://example.test"}, {"unexpected"}} {
		ok, err := login(filepath.Join(t.TempDir(), "session.json"), args)
		if ok || (args[0] != "--help" && err == nil) {
			t.Fatalf("login should not enter player for %v: ok=%v err=%v", args, ok, err)
		}
	}
}

func TestSaveLoginPreservesPlaybackMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != "POST" || request.URL.Path != "/music/api/v1/user/password-login" {
			t.Error("unexpected login request")
		}
		writer.Write([]byte(`{"code":0,"data":{"userToken":"test-session"}}`))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "session.json")
	if err := saveLogin(context.Background(), path, config.Config{PlaybackMode: 2}, server.URL, "tester", "test-password"); err != nil {
		t.Fatal(err)
	}
	account, err := config.Load(path)
	if err != nil || account.PlaybackMode != 2 || account.Token != "test-session" || account.Server != server.URL || account.Username != "tester" {
		t.Fatal("successful login did not preserve mode and save the new session")
	}
}

func TestVersionText(t *testing.T) {
	origVersion, origCommit, origDate := version, commit, date
	t.Cleanup(func() {
		version, commit, date = origVersion, origCommit, origDate
	})

	version, commit, date = "dev", "", ""
	if got := versionText(); !strings.HasPrefix(got, "fnmusic-tui dev") {
		t.Fatalf("unexpected development version: %q", got)
	}

	version, commit, date = "0.1.0", "abc1234", ""
	if got := versionText(); got != "fnmusic-tui 0.1.0 (abc1234)" {
		t.Fatalf("got %q, want %q", got, "fnmusic-tui 0.1.0 (abc1234)")
	}

	version, commit, date = "0.1.0", "abc1234", "2026-11-20T00:00:00Z"
	if got := versionText(); got != "fnmusic-tui 0.1.0 (abc1234, 2026-11-20T00:00:00Z)" {
		t.Fatalf("got %q, want %q", got, "fnmusic-tui 0.1.0 (abc1234, 2026-11-20T00:00:00Z)")
	}
}
