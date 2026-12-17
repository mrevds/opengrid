package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/app/dto"
)

// releasesAPI is the GitHub endpoint of the latest published release (overridden in tests).
var releasesAPI = "https://api.github.com/repos/mrevds/opengrid/releases/latest"

// CheckForUpdates asks GitHub for the latest release. Nothing about the user is sent.
func (a *App) CheckForUpdates() (dto.UpdateInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return dto.UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "OpenGrid/"+appVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return dto.UpdateInfo{}, fmt.Errorf("cannot reach GitHub: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return dto.UpdateInfo{Current: appVersion, Latest: appVersion, Command: updateCommand()}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return dto.UpdateInfo{}, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return dto.UpdateInfo{}, fmt.Errorf("unexpected GitHub response: %w", err)
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	notes := rel.Body
	if len([]rune(notes)) > 1500 {
		notes = string([]rune(notes)[:1500]) + "…"
	}
	return dto.UpdateInfo{
		Current: appVersion,
		Latest:  latest,
		Newer:   compareVersions(latest, appVersion) > 0,
		URL:     rel.HTMLURL,
		Notes:   notes,
		Command: updateCommand(),
	}, nil
}

// updateCommand is what the user runs in a terminal to update.
func updateCommand() string {
	if runtime.GOOS == "windows" {
		return "irm https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.ps1 | iex"
	}
	return "curl -fsSL https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.sh | bash"
}

// compareVersions compares dotted versions numerically ("0.10.0" > "0.9.1");
// a pre-release suffix ("1.0.0-rc1") sorts before the release.
func compareVersions(a, b string) int {
	split := func(v string) ([]int, bool) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		core, _, hasPre := strings.Cut(v, "-")
		parts := strings.Split(core, ".")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				n = 0
			}
			out = append(out, n)
		}
		return out, hasPre
	}
	x, xp := split(a)
	y, yp := split(b)
	for i := range max(len(x), len(y)) {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			if p > q {
				return 1
			}
			return -1
		}
	}
	switch {
	case xp && !yp:
		return -1
	case !xp && yp:
		return 1
	}
	return 0
}

// OpenReleasesPage opens the project's releases page (only this project's pages are allowed).
func (a *App) OpenReleasesPage(url string) error {
	if !strings.HasPrefix(url, appRepoURL+"/releases") {
		url = appRepoURL + "/releases"
	}
	return a.env.OpenURL(url)
}
