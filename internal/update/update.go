package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const latestURL = "https://api.github.com/repos/qbmzc/fnmusic-tui/releases/latest"

var releaseVersion = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)$`)

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type Release struct {
	Version string  `json:"tag_name"`
	Assets  []Asset `json:"assets"`
}

type Client struct {
	HTTP      *http.Client
	LatestURL string
}

func New() Client {
	return Client{HTTP: &http.Client{Timeout: 15 * time.Second}, LatestURL: latestURL}
}

func (client Client) Check(ctx context.Context, current string) (*Release, error) {
	response, err := client.get(ctx, client.LatestURL)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("检查更新返回 HTTP %d", response.StatusCode)
	}
	var release Release
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return nil, err
	}
	latest := releaseVersion.FindStringSubmatch(release.Version)
	if latest == nil {
		return nil, errors.New("发布版本号格式不正确")
	}
	installed := releaseVersion.FindStringSubmatch(current)
	if installed == nil {
		return &release, nil
	}
	for index := 1; index <= 3; index++ {
		newPart, _ := strconv.Atoi(latest[index])
		oldPart, _ := strconv.Atoi(installed[index])
		if newPart > oldPart {
			return &release, nil
		}
		if newPart < oldPart {
			return nil, nil
		}
	}
	return nil, nil
}

func (client Client) get(ctx context.Context, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "fnmusic-tui")
	return client.HTTP.Do(request)
}

func (client Client) Install(ctx context.Context, release Release, executable string) error {
	target, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	if strings.Contains(filepath.ToSlash(target), "/Caskroom/") || strings.Contains(filepath.ToSlash(target), "/Cellar/") {
		return errors.New("Homebrew 安装请运行 brew upgrade --cask qbmzc/tap/fnmusic-tui")
	}
	name := fmt.Sprintf("fnmusic-tui_%s_%s_%s.tar.gz", strings.TrimPrefix(release.Version, "v"), runtime.GOOS, runtime.GOARCH)
	var archiveURL, checksumURL string
	for _, asset := range release.Assets {
		switch asset.Name {
		case name:
			archiveURL = asset.URL
		case "checksums.txt":
			checksumURL = asset.URL
		}
	}
	if archiveURL == "" || checksumURL == "" {
		return errors.New("发布包缺少当前平台文件或 checksums.txt")
	}
	checksums, err := client.get(ctx, checksumURL)
	if err != nil {
		return err
	}
	defer checksums.Body.Close()
	if checksums.StatusCode != http.StatusOK {
		return fmt.Errorf("下载校验和返回 HTTP %d", checksums.StatusCode)
	}
	raw, err := io.ReadAll(checksums.Body)
	if err != nil {
		return err
	}
	expected := ""
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			expected = fields[0]
		}
	}
	if expected == "" {
		return errors.New("校验和文件中找不到当前平台发布包")
	}
	archive, err := os.CreateTemp("", "fnmusic-update-*.tar.gz")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	response, err := client.get(ctx, archiveURL)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新返回 HTTP %d", response.StatusCode)
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, hash), response.Body); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return errors.New("更新包 SHA-256 校验失败，未替换程序")
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	compressed, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	for {
		entry, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("更新包中没有 fnmusic-tui 可执行文件")
		}
		if err != nil {
			return err
		}
		if entry.Typeflag != tar.TypeReg || entry.Name != "fnmusic-tui" {
			continue
		}
		staged, err := os.CreateTemp(filepath.Dir(target), ".fnmusic-update-*")
		if err != nil {
			return err
		}
		defer os.Remove(staged.Name())
		defer staged.Close()
		if _, err := io.Copy(staged, reader); err != nil {
			return err
		}
		if err := staged.Chmod(0755); err != nil {
			return err
		}
		if err := staged.Close(); err != nil {
			return err
		}
		return os.Rename(staged.Name(), target)
	}
}
