package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"fnmusic-tui/internal/feiniu"
)

type ResumePoint struct {
	Track   feiniu.Track   `json:"track"`
	Seconds float64        `json:"seconds"`
	Queue   []feiniu.Track `json:"queue,omitempty"`
	Source  ResumeSource   `json:"source,omitempty"`
}

type ResumeSource struct {
	Library      uint8  `json:"library"`
	Query        string `json:"query,omitempty"`
	PlaylistGUID string `json:"playlistGUID,omitempty"`
	Page         int    `json:"page"`
	Total        int    `json:"total"`
}

func (p ResumePoint) Available() bool { return p.Track.GUID != "" && p.Seconds > 0 }

type savedResume struct {
	Server   string      `json:"server"`
	Username string      `json:"username"`
	Point    ResumePoint `json:"point"`
}

func LoadResume(sessionPath string, account Config) (ResumePoint, error) {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(sessionPath), "resume.json"))
	if errors.Is(err, os.ErrNotExist) {
		return ResumePoint{}, nil
	}
	if err != nil {
		return ResumePoint{}, err
	}
	var saved savedResume
	if err := json.Unmarshal(raw, &saved); err != nil {
		return ResumePoint{}, err
	}
	if saved.Server != account.Server || saved.Username != account.Username || !saved.Point.Available() {
		return ResumePoint{}, nil
	}
	return saved.Point, nil
}

func SaveResume(sessionPath string, account Config, point ResumePoint) error {
	path := filepath.Join(filepath.Dir(sessionPath), "resume.json")
	return writeJSON(path, savedResume{account.Server, account.Username, point})
}
