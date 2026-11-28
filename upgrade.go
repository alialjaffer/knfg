package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	repoName    = "alialjaffer/knfg"
	brewFormula = "alialjaffer/tap/knfg"
)

var (
	latestReleaseURL = "https://github.com/" + repoName + "/releases/latest"
	releasesAPI      = "https://api.github.com/repos/" + repoName + "/releases/latest"
	downloadURL      = "https://github.com/" + repoName + "/releases/download"
	httpClient       = &http.Client{Timeout: 2 * time.Minute}
)

// The releases page redirects to the newest tag. It is not the API, so it is
// not subject to the 60-request unauthenticated API budget that returns 403 on
// shared egress IPs.
var noRedirectClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type installMethod string

const (
	installHomebrew installMethod = "homebrew"
	installRelease  installMethod = "release"
	installDev      installMethod = "dev"
)

func detectMethod(exe, ver string) installMethod {
	if strings.Contains(filepath.ToSlash(exe), "/Cellar/") {
		return installHomebrew
	}
	if ver == "" || ver == "dev" {
		return installDev
	}
	return installRelease
}

func (a *app) runUpgrade(yes bool, ver, exe string) error {
	method := detectMethod(exe, ver)
	if method == installDev {
		return fmt.Errorf("knfg %s is a development build; upgrade only handles installed releases. Build from source, or: brew install %s", ver, brewFormula)
	}

	tag, err := latestTag()
	if err != nil {
		return fmt.Errorf("checking the latest release: %w", err)
	}
	latest := strings.TrimPrefix(tag, "v")
	if !isNewer(latest, ver) {
		fmt.Fprintf(a.out, "knfg %s is up to date.\n", ver)
		return nil
	}

	fmt.Fprintf(a.out, "new version available: %s -> %s\n", ver, latest)
	if !yes {
		if !a.ttyIn {
			return fmt.Errorf("not a terminal; pass --yes to upgrade without prompting")
		}
		ask, _ := newPrompter(bufio.NewReader(a.in), a.out)
		ok, err := ask("upgrade?", false)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
	}

	if method == installHomebrew {
		c := exec.Command("brew", "upgrade", brewFormula)
		c.Stdout, c.Stderr = a.out, a.err
		if err := c.Run(); err != nil {
			return fmt.Errorf("brew upgrade %s: %w", brewFormula, err)
		}
	} else if err := downloadAndReplace(tag, exe); err != nil {
		return err
	}

	fmt.Fprintf(a.out, "upgraded to %s\n", latest)
	return nil
}

func latestTag() (string, error) {
	if tag, err := tagFromRedirect(); err == nil && tag != "" {
		return tag, nil
	}
	return tagFromAPI()
}

func tagFromRedirect() (string, error) {
	req, err := http.NewRequest(http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("no redirect from %s", latestReleaseURL)
	}
	tag := path.Base(strings.TrimRight(loc, "/"))
	if !strings.HasPrefix(tag, "v") {
		return "", fmt.Errorf("unexpected redirect target %q", loc)
	}
	return tag, nil
}

func tagFromAPI() (string, error) {
	resp, err := httpClient.Get(releasesAPI)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", releasesAPI, resp.Status)
	}
	var r struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.TagName == "" {
		return "", fmt.Errorf("unexpected response from %s", releasesAPI)
	}
	return r.TagName, nil
}

func isNewer(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	if pa == nil || pb == nil {
		return false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func versionParts(v string) []int {
	core, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	var parts []int
	for _, s := range strings.Split(core, ".") {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}

func assetSuffix() string { return runtime.GOOS + "-" + runtime.GOARCH }

func checksumFor(sums, asset string) string {
	for _, line := range strings.Split(sums, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == asset {
			return f[0]
		}
	}
	return ""
}

func downloadAndReplace(tag, exe string) error {
	asset := "knfg-" + assetSuffix()
	body, err := httpGet(downloadURL + "/" + tag + "/" + asset)
	if err != nil {
		return fmt.Errorf("no release binary for %s: %w", assetSuffix(), err)
	}
	sums, err := httpGet(downloadURL + "/" + tag + "/checksums.txt")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	want := checksumFor(string(sums), asset)
	if want == "" || hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("checksum mismatch for %s; refusing to install", asset)
	}

	tmp, err := os.CreateTemp(filepath.Dir(exe), ".knfg-upgrade-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s (try sudo): %w", exe, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), exe)
}

func httpGet(url string) ([]byte, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}
