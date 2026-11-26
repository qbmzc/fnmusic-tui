package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
)

func mouseOnText(t *testing.T, model Model, text string) tea.MouseClickMsg {
	t.Helper()
	for row, line := range strings.Split(ansi.Strip(model.View().Content), "\n") {
		if index := strings.Index(line, text); index >= 0 {
			return tea.MouseClickMsg{X: ansi.StringWidth(line[:index]), Y: row, Button: tea.MouseLeft}
		}
	}
	t.Fatalf("text %q not visible", text)
	return tea.MouseClickMsg{}
}

func TestMouseSelectsAndPlaysVisibleSong(t *testing.T) {
	requested := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requested <- request.URL.Query().Get("guid")
		http.NotFound(w, request)
	}))
	defer server.Close()
	api, err := feiniu.New(server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{48, 18}, {80, 24}, {110, 30}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			model := New(api, nil, false)
			model.width, model.height, model.loading, model.page = size[0], size[1], false, 2
			for index := range 30 {
				model.tracks = append(model.tracks, feiniu.Track{GUID: fmt.Sprint(index), Title: fmt.Sprintf("鼠标歌曲%02d", index)})
			}
			model.total = 100
			model.queue, model.current = DemoTracks()[:1], 0
			for range 20 {
				result, _ := model.Update(tea.MouseWheelMsg{X: size[0] / 2, Y: 6, Button: tea.MouseWheelDown})
				model = result.(Model)
			}
			if model.libraryScroll == 0 {
				t.Fatal("wheel did not scroll the song list")
			}
			index := model.libraryScroll
			click := mouseOnText(t, model, model.tracks[index].Title)
			result, command := model.Update(click)
			model = result.(Model)
			if command != nil || model.cursor != index || model.libraryScroll != index || model.current != 0 || model.queue[0].GUID != "0" {
				t.Fatal("single click should only select and preserve the viewport and playback")
			}
			if again := mouseOnText(t, model, model.tracks[index].Title); again.Y != click.Y {
				t.Fatal("selected row moved under the mouse")
			}
			result, command = model.Update(click)
			if !result.(Model).busy || command == nil {
				t.Fatal("double click should open the selected song")
			}
			played := command().(playedMsg)
			if played.index != index || played.page.number != 2 || played.page.source != model.trackSource() || <-requested != model.tracks[index].GUID {
				t.Fatal("double click lost the browsing queue or selected song")
			}
		})
	}
}

func TestMouseNavigationAndInputIsolation(t *testing.T) {
	model := New(nil, nil, true)
	model.width, model.height = 110, 30
	if model.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("mouse reporting is disabled")
	}
	for _, test := range []struct {
		label string
		view  libraryView
	}{{"2 我的收藏", favoriteSongs}, {"4 最近播放", recentSongs}, {"3 我的歌单", playlists}} {
		result, _ := model.Update(mouseOnText(t, model, test.label))
		model = result.(Model)
		if model.library != test.view {
			t.Fatalf("clicking %q did not switch libraries", test.label)
		}
	}
	click := mouseOnText(t, model, "夜间漫游")
	result, _ := model.Update(click)
	result, _ = result.(Model).Update(click)
	model = result.(Model)
	if model.library != playlistSongs || model.playlist.GUID != "night" {
		t.Fatal("double click did not open the playlist")
	}
	result, _ = model.Update(mouseOnText(t, model, "l 歌词"))
	model = result.(Model)
	if !model.showLyrics {
		t.Fatal("sidebar did not open lyrics")
	}
	result, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	model = result.(Model)
	result, _ = model.Update(mouseOnText(t, model, "/ 搜索歌曲"))
	model = result.(Model)
	if !model.searching {
		t.Fatal("clicking search did not focus input")
	}
	result, command := model.Update(tea.MouseClickMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	if command != nil || result.(Model).library != playlistSongs || !result.(Model).searching {
		t.Fatal("mouse should not navigate away from active search input")
	}
}

func TestMouseWheelScrollsHelpAndPlainLyrics(t *testing.T) {
	model := New(nil, nil, true)
	model.width, model.height, model.showHelp = 48, 18, true
	result, _ := model.Update(tea.MouseWheelMsg{X: 12, Y: 6, Button: tea.MouseWheelDown})
	model = result.(Model)
	if model.helpScroll != 1 || model.cursor != 0 {
		t.Fatal("wheel did not scroll help independently")
	}
	model.showHelp, model.showLyrics = false, true
	model.lyrics = parseLyrics("第一句\n第二句\n第三句")
	result, _ = model.Update(tea.MouseWheelMsg{X: 12, Y: 6, Button: tea.MouseWheelDown})
	model = result.(Model)
	if model.lyricScroll != 1 || model.cursor != 0 {
		t.Fatal("wheel did not scroll plain lyrics independently")
	}
	result, _ = model.Update(tea.MouseWheelMsg{X: 12, Y: 6, Button: tea.MouseWheelUp})
	if result.(Model).lyricScroll != 0 {
		t.Fatal("wheel up did not scroll back")
	}
}

func TestMousePagingAndIgnoredClicks(t *testing.T) {
	model := New(nil, nil, false)
	model.tracks, model.total, model.loading = DemoTracks(), 100, false
	model.queue, model.current = DemoTracks()[:1], 0
	for _, message := range []tea.MouseClickMsg{
		{X: 20, Y: 5, Button: tea.MouseRight},
		{X: 20, Y: 0, Button: tea.MouseLeft},
		{X: 20, Y: 4, Button: tea.MouseLeft},
		{X: 20, Y: 13, Button: tea.MouseLeft},
	} {
		result, command := model.Update(message)
		if command != nil || result.(Model).cursor != 0 || result.(Model).busy {
			t.Fatal("click outside song rows should not select or play")
		}
	}
	layout := model.layout()
	result, command := model.Update(tea.MouseClickMsg{X: layout.mainX + layout.mainWidth - 2, Y: layout.bodyHeight + 1, Button: tea.MouseLeft})
	model = result.(Model)
	if command == nil || model.page != 2 || !model.loading || len(model.queue) != 1 || model.current != 0 {
		t.Fatal("clicking next page should load browsing data and retain playback")
	}
}

func TestMouseControlsRealMPV(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	engine, err := player.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	file := filepath.Join(t.TempDir(), "silence.wav")
	if err := os.WriteFile(file, silentWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := engine.Command("set_property", "pause", true); err != nil {
		t.Fatal(err)
	}
	if err := engine.Play(file, nil, 0.25); err != nil {
		t.Fatal(err)
	}
	wait := func(name string, value string) {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event, open := <-engine.Events:
				if !open {
					t.Fatal("mpv exited")
				}
				var data any
				_ = json.Unmarshal(event.Data, &data)
				if event.Event == name || event.Name == name && fmt.Sprint(data) == value {
					return
				}
			case <-timer.C:
				t.Fatalf("missing mpv event %s=%s", name, value)
			}
		}
	}
	wait("file-loaded", "")
	model := New(nil, engine, false)
	model.queue, model.current, model.duration, model.loading = DemoTracks()[:1], 0, 2, false
	model.width = 99
	run := func(message tea.Msg) {
		t.Helper()
		result, command := model.Update(message)
		model = result.(Model)
		if command == nil {
			t.Fatal("mouse control did not send a command")
		}
		if err := command().(commandMsg).err; err != nil {
			t.Fatal(err)
		}
	}
	click := mouseOnText(t, model, "00:00 ─")
	click.X += 6
	run(click)
	wait("time-pos", "0")
	click.X = 48
	run(click)
	wait("time-pos", "1")
	model.showLyrics, model.position = true, 0.5
	model.lyrics = parseLyrics("[00:00]上一句\n[00:00.5]" + strings.Repeat("长歌词", 12) + "\n[00:00.5]翻译\n[00:01]下一句")
	model.width, model.height = 110, 30
	run(mouseOnText(t, model, "翻译"))
	wait("time-pos", "0.5")
	for _, size := range [][2]int{{48, 24}, {80, 24}, {110, 30}} {
		if err := engine.Command("seek", 1, "absolute+exact"); err != nil {
			t.Fatal(err)
		}
		wait("time-pos", "1")
		model.width, model.height = size[0], size[1]
		click := mouseOnText(t, model, "长歌词")
		click.Y++
		run(click)
		wait("time-pos", "0.5")
	}
	model.showLyrics = false
	click = mouseOnText(t, model, "VOL")
	run(tea.MouseWheelMsg{X: click.X, Y: click.Y, Button: tea.MouseWheelDown})
	wait("volume", "65")
	click = mouseOnText(t, model, "▶")
	run(click)
	wait("pause", "false")
}
