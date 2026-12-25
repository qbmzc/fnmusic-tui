package player

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

type Event struct {
	Event  string          `json:"event"`
	Name   string          `json:"name"`
	Data   json.RawMessage `json:"data"`
	Reason string          `json:"reason"`
	Error  string          `json:"error"`
	Args   []string        `json:"args"`
}

// MediaSkip returns the queue offset requested by macOS through mpv.
func (e Event) MediaSkip() int {
	if e.Event != "client-message" || len(e.Args) != 2 || e.Args[0] != "feiniu-media" {
		return 0
	}
	switch e.Args[1] {
	case "next":
		return 1
	case "previous":
		return -1
	default:
		return 0
	}
}

const macMediaBindings = `NEXT script-message feiniu-media next
PREV script-message feiniu-media previous
PLAY cycle pause
PLAYPAUSE cycle pause
PLAYONLY set pause no
PAUSE set pause yes
PAUSEONLY set pause yes
`

type MPV struct {
	cmd             *exec.Cmd
	socket, dir     string
	events          net.Conn
	Events          chan Event
	done            chan error
	stop            chan struct{}
	closeAudioWatch func()
}

func Start() (*MPV, error) {
	binary, err := exec.LookPath("mpv")
	if err != nil {
		return nil, errors.New("未找到 mpv，请先安装 mpv")
	}
	dir, err := os.MkdirTemp("", "feiniu-mpv-")
	if err != nil {
		return nil, err
	}
	p := &MPV{dir: dir, socket: filepath.Join(dir, "ipc"), Events: make(chan Event, 64), done: make(chan error, 1), stop: make(chan struct{})}
	args := []string{"--idle=yes", "--no-config", "--no-video", "--audio-display=no", "--no-terminal",
		// mpv otherwise buffers up to 150 MiB ahead, which holds whole lossless tracks in memory.
		"--demuxer-max-bytes=32MiB", "--demuxer-max-back-bytes=8MiB",
		"--input-ipc-server=" + p.socket}
	script := filepath.Join(dir, "fnmusic-metadata.lua")
	if err := os.WriteFile(script, []byte(metadataScript), 0600); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	args = append(args, "--script="+script)
	if runtime.GOOS == "darwin" {
		inputConf := filepath.Join(dir, "input.conf")
		if err := os.WriteFile(inputConf, []byte(macMediaBindings), 0600); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
		args = append(args, "--input-media-keys=yes", "--input-conf="+inputConf)
	}
	p.cmd = exec.Command(binary, args...)
	// glibc otherwise keeps freed cache memory in separate per-thread arenas on each track change.
	p.cmd.Env = append(os.Environ(), "MALLOC_ARENA_MAX=2")
	if err := p.cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	go func() { p.done <- p.cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p.events, err = net.DialTimeout("unix", p.socket, 100*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		p.Close()
		return nil, fmt.Errorf("连接 mpv 失败: %w", err)
	}
	encoder := json.NewEncoder(p.events)
	for i, name := range []string{"time-pos", "duration", "pause", "volume"} {
		if err := encoder.Encode(map[string]any{"command": []any{"observe_property", i + 1, name}}); err != nil {
			p.Close()
			return nil, err
		}
	}
	go func() {
		defer close(p.Events)
		scanner := bufio.NewScanner(p.events)
		for scanner.Scan() {
			var e Event
			if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
				continue
			}
			if e.Event != "" {
				select {
				case p.Events <- e:
				case <-p.stop:
					return
				}
			}
		}
	}()
	if err := p.watchAudioOutput(); err != nil {
		p.Close()
		return nil, fmt.Errorf("初始化耳机断开监听失败: %w", err)
	}
	return p, nil
}

func (p *MPV) Command(args ...any) error {
	conn, err := net.DialTimeout("unix", p.socket, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	if err := json.NewEncoder(conn).Encode(map[string]any{"command": args, "request_id": 1}); err != nil {
		return err
	}
	decoder := json.NewDecoder(conn)
	for {
		var reply struct {
			ID    int    `json:"request_id"`
			Error string `json:"error"`
		}
		if err := decoder.Decode(&reply); err != nil {
			return err
		}
		if reply.ID == 1 {
			if reply.Error != "success" {
				return fmt.Errorf("mpv: %s", reply.Error)
			}
			return nil
		}
	}
}

// An mpv EDL gives the segment its own timeline for seeking, resume and EOF.
// The byte count keeps commas and semicolons in the stream URL literal.
func CueSegment(address string, offset, duration time.Duration) string {
	return fmt.Sprintf("edl://%%%d%%%s,%.3f,%.3f", len(address), address, offset.Seconds(), duration.Seconds())
}

func (p *MPV) Play(address string, headers map[string]string, startSeconds float64) error {
	start := "none"
	if startSeconds > 0 {
		start = strconv.FormatFloat(startSeconds, 'f', 3, 64)
	}
	if err := p.Command("set_property", "options/start", start); err != nil {
		return err
	}
	fields := make([]string, 0, len(headers))
	for k, v := range headers {
		fields = append(fields, k+": "+v)
	}
	if err := p.Command("set_property", "http-header-fields", fields); err != nil {
		return err
	}
	return p.Command("loadfile", address, "replace")
}

func (p *MPV) SetCover(data []byte) error {
	path := filepath.Join(p.dir, "now-playing-cover.img")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return p.Command("video-add", path, "auto")
}

func (p *MPV) Close() {
	if p.closeAudioWatch != nil {
		p.closeAudioWatch()
	}
	close(p.stop)
	if p.events != nil {
		p.events.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		if err := p.Command("quit"); err != nil {
			_ = p.cmd.Process.Kill()
		}
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			_ = p.cmd.Process.Kill()
			<-p.done
		}
	}
	os.RemoveAll(p.dir)
}
