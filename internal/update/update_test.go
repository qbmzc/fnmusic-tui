package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCheckVersions(t *testing.T) {
	for _, test := range []struct {
		current, latest string
		newer           bool
	}{
		{"0.1.0", "v0.1.1", true}, {"v0.2.0", "v0.10.0", true},
		{"0.2.0", "v0.2.0", false}, {"1.0.0", "v0.9.9", false},
		{"0.1.0-dev", "v0.1.0", true},
	} {
		t.Run(test.current+"-"+test.latest, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				json.NewEncoder(writer).Encode(Release{Version: test.latest})
			}))
			defer server.Close()
			client := Client{HTTP: server.Client(), LatestURL: server.URL}
			release, err := client.Check(context.Background(), test.current)
			if err != nil || (release != nil) != test.newer {
				t.Fatalf("unexpected check result: %+v, %v", release, err)
			}
		})
	}
}

func TestCheckNoReleaseAndHTTPFailure(t *testing.T) {
	for _, status := range []int{404, 403, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.WriteHeader(status)
		}))
		client := Client{HTTP: server.Client(), LatestURL: server.URL}
		release, err := client.Check(context.Background(), "0.1.0")
		server.Close()
		if release != nil || (err != nil) != (status != 404) {
			t.Fatalf("HTTP %d: %+v, %v", status, release, err)
		}
	}
}

func TestInstallVerifiesArchiveAndPreservesSymlink(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(fmt.Sprint(valid), func(t *testing.T) {
			var archive bytes.Buffer
			compressed := gzip.NewWriter(&archive)
			writer := tar.NewWriter(compressed)
			binary := []byte("test release executable")
			if err := writer.WriteHeader(&tar.Header{Name: "fnmusic-tui", Mode: 0755, Size: int64(len(binary)), Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			if _, err := writer.Write(binary); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := compressed.Close(); err != nil {
				t.Fatal(err)
			}
			name := fmt.Sprintf("fnmusic-tui_0.2.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
			hash := sha256.Sum256(archive.Bytes())
			if !valid {
				hash = sha256.Sum256([]byte("different content"))
			}
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/checksums" {
					fmt.Fprintf(writer, "%x  %s\n", hash, name)
					return
				}
				writer.Write(archive.Bytes())
			}))
			defer server.Close()
			folder := t.TempDir()
			target, link := filepath.Join(folder, "binary"), filepath.Join(folder, "fnmusic-tui")
			if err := os.WriteFile(target, []byte("old executable"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			release := Release{Version: "v0.2.0", Assets: []Asset{{Name: name, URL: server.URL + "/archive"}, {Name: "checksums.txt", URL: server.URL + "/checksums"}}}
			client := Client{HTTP: server.Client()}
			err := client.Install(context.Background(), release, link)
			if (err == nil) != valid {
				t.Fatalf("install: %v", err)
			}
			data, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			want := binary
			if !valid {
				want = []byte("old executable")
			}
			if !bytes.Equal(data, want) {
				t.Fatal("installer replaced the wrong file or installed an unverified archive")
			}
			if _, err := os.Readlink(link); err != nil {
				t.Fatal("installation replaced the symlink")
			}
			info, _ := os.Stat(target)
			if info.Mode().Perm() != 0755 {
				t.Fatal("installed binary is not executable")
			}
		})
	}
}
