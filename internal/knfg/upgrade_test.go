package knfg

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectMethod(t *testing.T) {
	cases := []struct {
		exe, ver string
		want     installMethod
	}{
		{"/opt/homebrew/Cellar/knfg/0.1.0/bin/knfg", "0.1.0", installHomebrew},
		{"/usr/local/Cellar/knfg/0.1.1/bin/knfg", "0.1.1", installHomebrew},
		{"/Users/h/.local/bin/knfg", "0.1.0", installRelease},
		{"/Users/h/.local/bin/knfg", "dev", installDev},
		{"/Users/h/knfg/bin/knfg", "", installDev},
	}
	for _, c := range cases {
		if got := detectMethod(c.exe, c.ver); got != c.want {
			t.Errorf("detectMethod(%q, %q) = %q, want %q", c.exe, c.ver, got, c.want)
		}
	}
}

func TestIsNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.1.1", "0.1.0", true},
		{"0.1.0", "0.1.1", false},
		{"0.2.0", "0.10.0", false},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.1-rc1", "0.1.0", true},
		{"v0.1.1", "0.1.0", true},
		{"nightly", "0.1.0", false},
	}
	for _, c := range cases {
		if got := isNewer(c.a, c.b); got != c.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sums := "aaa111  knfg-linux-amd64\nbbb222  knfg-darwin-arm64\n"
	if got := checksumFor(sums, "knfg-darwin-arm64"); got != "bbb222" {
		t.Fatalf("got %q", got)
	}
	if got := checksumFor(sums, "knfg-windows-amd64"); got != "" {
		t.Fatalf("missing asset gave %q", got)
	}
}

func fakeRelease(t *testing.T, body []byte, corrupt bool) *httptest.Server {
	t.Helper()
	sum := sha256.Sum256(body)
	manifest := hex.EncodeToString(sum[:]) + "  knfg-" + assetSuffix() + "\n"
	if corrupt {
		manifest = strings.Repeat("0", 64) + "  knfg-" + assetSuffix() + "\n"
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			w.Write([]byte(manifest))
		case strings.HasSuffix(r.URL.Path, "/knfg-"+assetSuffix()):
			w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestDownloadAndReplace(t *testing.T) {
	body := []byte("fake binary payload")
	srv := fakeRelease(t, body, false)
	defer srv.Close()
	old := downloadURL
	downloadURL = srv.URL
	defer func() { downloadURL = old }()

	exe := filepath.Join(t.TempDir(), "knfg")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := downloadAndReplace("v0.1.1", exe); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(body) {
		t.Fatalf("binary is %q", got)
	}
	fi, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
}

func TestDownloadAndReplaceRefusesBadChecksum(t *testing.T) {
	srv := fakeRelease(t, []byte("payload"), true)
	defer srv.Close()
	old := downloadURL
	downloadURL = srv.URL
	defer func() { downloadURL = old }()

	exe := filepath.Join(t.TempDir(), "knfg")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := downloadAndReplace("v0.1.1", exe); err == nil {
		t.Fatal("checksum mismatch accepted")
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("binary was replaced anyway: %q", got)
	}
}

func TestUpgradeRefusesDevBuild(t *testing.T) {
	root := t.TempDir()
	var buf strings.Builder
	a := &app{root: root, out: &buf, err: &buf, in: strings.NewReader(""), isTTY: false, ttyIn: false}
	if err := a.runUpgrade(true, "dev", "/usr/local/bin/knfg"); err == nil {
		t.Fatal("dev build upgraded")
	} else if !strings.Contains(err.Error(), "development build") {
		t.Fatalf("error %v", err)
	}
}

func TestLatestTagUsesRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v9.9.9", http.StatusFound)
	}))
	defer srv.Close()

	oldURL, oldAPI := latestReleaseURL, releasesAPI
	latestReleaseURL = srv.URL
	releasesAPI = srv.URL + "/api-latest"
	defer func() { latestReleaseURL, releasesAPI = oldURL, oldAPI }()

	got, err := latestTag()
	if err != nil {
		t.Fatal(err)
	}
	if got != "v9.9.9" {
		t.Fatalf("got %q", got)
	}
}

func TestLatestTagFallsBackToAPI(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.9.8"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	oldURL, oldAPI := latestReleaseURL, releasesAPI
	latestReleaseURL = srv.URL + "/no-redirect"
	releasesAPI = srv.URL + "/latest"
	defer func() { latestReleaseURL, releasesAPI = oldURL, oldAPI }()

	got, err := latestTag()
	if err != nil {
		t.Fatal(err)
	}
	if got != "v9.9.8" {
		t.Fatalf("got %q", got)
	}
}
