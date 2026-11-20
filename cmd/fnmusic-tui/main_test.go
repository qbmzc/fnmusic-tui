package main

import "testing"

func TestVersionText(t *testing.T) {
	origVersion, origCommit, origDate := version, commit, date
	t.Cleanup(func() {
		version, commit, date = origVersion, origCommit, origDate
	})

	version, commit, date = "dev", "", ""
	if got := versionText(); got != "fnmusic-tui dev" {
		t.Fatalf("got %q, want %q", got, "fnmusic-tui dev")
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
