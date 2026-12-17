package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.10.0", "0.9.1", 1},
		{"v1.2.0", "1.2", 0},
		{"1.0.0-rc1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc1", 1},
		{"0.1.0", "0.2.0", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCheckForUpdates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "OpenGrid/"+appVersion {
			t.Errorf("user agent %q", ua)
		}
		_, _ = w.Write([]byte(`{"tag_name":"v99.0.0","html_url":"https://github.com/mrevds/opengrid/releases/tag/v99.0.0","body":"New release"}`))
	}))
	defer srv.Close()
	old := releasesAPI
	releasesAPI = srv.URL
	defer func() { releasesAPI = old }()

	a := newTestApp(t)
	info, err := a.CheckForUpdates()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Newer || info.Latest != "99.0.0" || info.Current != appVersion || info.Command == "" || info.Notes != "New release" {
		t.Fatalf("info %+v", info)
	}
}
