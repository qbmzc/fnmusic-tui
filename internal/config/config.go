package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

type VisualMode int

const (
	Snow VisualMode = iota
	Off
)

type Config struct {
	VisualMode   VisualMode `json:"visualMode,omitempty"`
	Server       string     `json:"server"`
	Username     string     `json:"username"`
	Token        string     `json:"token"`
	DeviceID     string     `json:"deviceId"`
	PlaybackMode int        `json:"playbackMode,omitempty"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fnmusic-tui", "session.json"), nil
}

func Load(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	if c.PlaybackMode < 0 || c.PlaybackMode > 2 {
		c.PlaybackMode = 0
	}
	if c.VisualMode == 2 {
		c.VisualMode = Off
	}
	if c.VisualMode < Snow || c.VisualMode > Off {
		c.VisualMode = Snow
	}
	return c, err
}

func (c *Config) EnsureDeviceID() error {
	if c.DeviceID != "" {
		return nil
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return err
	}
	c.DeviceID = hex.EncodeToString(b[:])
	return nil
}

func Save(path string, c Config) error {
	return writeJSON(path, c)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return nil
}
