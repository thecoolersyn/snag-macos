package ffmpeg

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var srvURL string

func TestPickAssetBelow(t *testing.T) {
	assets := []asset{
		{Name: "ffmpeg-master-latest-win64-gpl.zip"},
		{Name: "ffmpeg-n9.0-latest-win64-gpl-9.0.zip"},
		{Name: "ffmpeg-n9.0-latest-win64-gpl-shared-9.0.zip"},
		{Name: "ffmpeg-n8.1-latest-win64-gpl-8.1.zip"},
		{Name: "checksums.sha256"},
	}
	for below, want := range map[int]string{0: "ffmpeg-n9.0-latest-win64-gpl-9.0.zip", 900: "ffmpeg-n8.1-latest-win64-gpl-8.1.zip", 1 << 20: "ffmpeg-n9.0-latest-win64-gpl-9.0.zip"} {
		a, _, err := pickAsset(assets, below)
		if err != nil || a.Name != want {
			t.Errorf("below %d: got %q %v, want %q", below, a.Name, err, want)
		}
	}
	if _, _, err := pickAsset(assets, 801); err == nil {
		t.Error("expected no build below 8.1")
	}
	if v := StableVersion("n8.1-3-g1234-20261020"); v != 801 {
		t.Errorf("StableVersion = %d", v)
	}
	if v := StableVersion("N-121913-gabc"); v != 0 {
		t.Errorf("master StableVersion = %d", v)
	}
}

func TestFetchChecksumBadURL(t *testing.T) {
	if _, err := fetchChecksum(context.Background(), &http.Client{}, "://bad", "ffmpeg.exe"); err == nil {
		t.Fatal("fetchChecksum with an invalid URL returned no error")
	}
}

func TestDownloadRequiresChecksum(t *testing.T) {
	original := releaseAPI
	defer func() { releaseAPI = original }()

	for _, tc := range []struct {
		name   string
		assets string
	}{
		{"no checksum asset", `[{"name":"ffmpeg-n9.0-latest-win64-gpl-9.0.zip","browser_download_url":"http://127.0.0.1/unused","size":10}]`},
		{"checksum not listed", `[{"name":"ffmpeg-n9.0-latest-win64-gpl-9.0.zip","browser_download_url":"http://127.0.0.1/unused","size":10},{"name":"checksums.sha256","browser_download_url":"SUMS","size":10}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/sums" {
					io.WriteString(w, "deadbeef  other.zip\n")
					return
				}
				io.WriteString(w, `{"assets":`+strings.ReplaceAll(tc.assets, `"SUMS"`, `"`+srvURL+`/sums"`)+`}`)
			}))
			defer srv.Close()
			srvURL = srv.URL // assigned before any request is served
			releaseAPI = srv.URL + "/release"
			if _, err := Download(context.Background(), t.TempDir(), 0, nil); err == nil {
				t.Fatal("Download succeeded without a usable checksum")
			}
		})
	}
}
