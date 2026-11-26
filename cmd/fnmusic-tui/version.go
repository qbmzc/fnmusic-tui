package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"
)

func buildVersion() (string, string, string) {
	buildVersion, buildCommit, buildDate := version, commit, date
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return buildVersion, buildCommit, buildDate
	}
	if strings.Contains(buildVersion, "dev") && strings.HasPrefix(info.Main.Version, "v") && !strings.Contains(info.Main.Version, "-") {
		buildVersion = info.Main.Version
	}
	modified := false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if buildCommit == "" {
				buildCommit = setting.Value[:min(7, len(setting.Value))]
			}
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if buildDate == "" && strings.Contains(buildVersion, "dev") {
		if executable, err := os.Executable(); err == nil {
			if info, err := os.Stat(executable); err == nil {
				buildDate = info.ModTime().UTC().Format(time.RFC3339)
			}
		}
	}
	if modified && commit == "" && !strings.HasSuffix(buildCommit, "-dirty") {
		buildCommit += "-dirty"
	}
	return buildVersion, buildCommit, buildDate
}

func versionText() string {
	buildVersion, buildCommit, buildDate := buildVersion()
	if buildCommit != "" && buildDate != "" {
		return fmt.Sprintf("fnmusic-tui %s (%s, %s)", buildVersion, buildCommit, buildDate)
	}
	if buildCommit != "" {
		return fmt.Sprintf("fnmusic-tui %s (%s)", buildVersion, buildCommit)
	}
	if buildDate != "" {
		return fmt.Sprintf("fnmusic-tui %s (%s)", buildVersion, buildDate)
	}
	return "fnmusic-tui " + buildVersion
}
