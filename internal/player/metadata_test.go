package player

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRealMPVMetadataOverridesEmbeddedTags(t *testing.T) {
	if os.Getenv("FEINIU_MPV_TEST") != "1" {
		t.Skip("requires installed mpv")
	}
	engine, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	file := filepath.Join(t.TempDir(), "tagged.wav")
	audio := wavWithInfo("Mojibake Title", "Mojibake Artist", "Mojibake Album")
	if err := os.WriteFile(file, audio, 0600); err != nil {
		t.Fatal(err)
	}
	play := func(metadata MediaMetadata) {
		t.Helper()
		if err := engine.SetMetadata(metadata); err != nil {
			t.Fatal(err)
		}
		if err := engine.Play(file, nil, 0); err != nil {
			t.Fatal(err)
		}
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event, open := <-engine.Events:
				if !open {
					t.Fatal("mpv exited")
				}
				if event.Event == "file-loaded" {
					return
				}
			case <-timer.C:
				t.Fatal("mpv did not load tagged WAV")
			}
		}
	}
	expect := func(name, want string) {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			got, err := mpvStringProperty(engine, name)
			if err == nil && got == want {
				return
			}
			select {
			case <-timer.C:
				t.Fatalf("%s = %q (%v), want %q", name, got, err, want)
			case <-time.After(25 * time.Millisecond):
			}
		}
	}

	play(MediaMetadata{Title: "不屑相思", Artist: "河图", Album: "不屑相思"})
	expect("media-title", "不屑相思")
	expect("metadata/by-key/title", "不屑相思")
	expect("metadata/by-key/artist", "河图")
	expect("metadata/by-key/album", "不屑相思")

	play(MediaMetadata{Title: "第二首", Artist: "第二歌手", Album: "第二专辑"})
	expect("media-title", "第二首")
	expect("metadata/by-key/title", "第二首")
	expect("metadata/by-key/artist", "第二歌手")
	expect("metadata/by-key/album", "第二专辑")

	unchanged, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(unchanged, audio) {
		t.Fatal("setting playback metadata modified the audio file")
	}
}

func mpvStringProperty(engine *MPV, name string) (string, error) {
	conn, err := net.DialTimeout("unix", engine.socket, time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return "", err
	}
	if err := json.NewEncoder(conn).Encode(map[string]any{"command": []any{"get_property", name}, "request_id": 1}); err != nil {
		return "", err
	}
	var reply struct {
		ID    int    `json:"request_id"`
		Error string `json:"error"`
		Data  string `json:"data"`
	}
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return "", err
	}
	if reply.ID != 1 || reply.Error != "success" {
		return "", fmt.Errorf("mpv: %s", reply.Error)
	}
	return reply.Data, nil
}

func wavWithInfo(title, artist, album string) []byte {
	silent := silentWAV()
	info := []byte("INFO")
	for _, tag := range []struct{ id, value string }{{"INAM", title}, {"IART", artist}, {"IPRD", album}} {
		chunk := make([]byte, 8+len(tag.value))
		copy(chunk, tag.id)
		binary.LittleEndian.PutUint32(chunk[4:], uint32(len(tag.value)))
		copy(chunk[8:], tag.value)
		if len(tag.value)%2 == 1 {
			chunk = append(chunk, 0)
		}
		info = append(info, chunk...)
	}
	list := make([]byte, 8+len(info))
	copy(list, "LIST")
	binary.LittleEndian.PutUint32(list[4:], uint32(len(info)))
	copy(list[8:], info)
	if len(info)%2 == 1 {
		list = append(list, 0)
	}

	body := append(append([]byte{}, silent[12:36]...), list...)
	body = append(body, silent[36:]...)
	audio := make([]byte, 12)
	copy(audio, "RIFF")
	binary.LittleEndian.PutUint32(audio[4:], uint32(4+len(body)))
	copy(audio[8:], "WAVE")
	return append(audio, body...)
}
