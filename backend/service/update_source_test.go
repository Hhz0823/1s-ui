package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
)

func TestPanelUpdateSources(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	if err := database.InitDB(t.TempDir() + "/panel.db"); err != nil {
		t.Fatal(err)
	}
	settings := &SettingService{}
	defer settings.saveSetting(updateSourceKey, "stable")
	if _, err := settings.GetAllSetting(); err != nil {
		t.Fatal(err)
	}
	if s, err := panelUpdateSource(); err != nil || s != "stable" {
		t.Fatal("default source", s, err)
	}
	for _, s := range []string{"branch:../other", "branch:some...ref", "branch://host", "branch:main?repo=x", "branch:main/", "branch:bad.lock", "branch:owner@{branch}", "wrong", "branch:"} {
		if validUpdateSource(s) {
			t.Fatalf("invalid source %q", s)
		}
	}
	if err := settings.Save(database.GetDB(), []byte(`{"updateSource":"branch:dev/desktop"}`)); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/branches":
			fmt.Fprint(w, `[{"name":"main"},{"name":"dev/desktop"},{"name":"bad..branch"}]`)
		case "/branches/dev/desktop":
			fmt.Fprint(w, `{"name":"dev/desktop","commit":{"sha":"head"}}`)
		case "/commits":
			if r.URL.Query().Get("sha") != "head" {
				t.Error("wrong branch")
			}
			fmt.Fprint(w, `[{"sha":"head"},{"sha":"base"}]`)
		case "/tags":
			fmt.Fprint(w, `[{"name":"v99.1.0-rc.2","commit":{"sha":"head"}},{"name":"v99.1.0-rc.1","commit":{"sha":"base"}},{"name":"v99.2.0","commit":{"sha":"elsewhere"}}]`)
		case "/releases":
			fmt.Fprint(w, `[{"tag_name":"v100.0.0","draft":true},{"tag_name":"v99.2.0","target_commitish":"dev/desktop"},{"tag_name":"v99.1.0-rc.1","prerelease":true},{"tag_name":"v99.1.0-rc.2","prerelease":true}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	old := panelRepoAPI
	panelRepoAPI = server.URL
	defer func() { panelRepoAPI = old }()
	s := &UpdateService{}
	names, err := s.Branches()
	if err != nil || strings.Join(names, ",") != "main,dev/desktop" {
		t.Fatal(names, err)
	}
	info, err := s.CheckVersion()
	if err != nil || info.Source != "branch:dev/desktop" || info.Latest != "99.1.0-rc.2" || !info.Prerelease || !info.UpdateAvailable || info.CanUpdate || info.CheckID == "" {
		t.Fatal(info, err)
	}
	if _, err := s.StartUpdate("changed"); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal("stale confirmation", err)
	}
	if _, err := fetchPanelSource("branch:missing"); err == nil {
		t.Fatal("silently fell back")
	}
	r, err := fetchPanelSource("preview")
	if err != nil || r.TagName != "v99.2.0" {
		t.Fatal(r.TagName, err)
	}
	a := releaseAsset{Name: "test", Size: 42, Digest: "sha256:" + strings.Repeat("b", 64), BrowserDownloadURL: githubAssetURL(panelRepo, r.TagName, "test")}
	if !verifiedPanelAsset(r, a) {
		t.Fatal("matching asset")
	}
	a.BrowserDownloadURL = githubAssetURL(panelRepo, "v99.0.0", "test")
	if verifiedPanelAsset(r, a) {
		t.Fatal("wrong release accepted")
	}
	if compareVersions("1.8.9-rc.9", "1.8.9-rc.10") >= 0 || compareVersions("1.8.9-rc.1", "1.8.9") >= 0 {
		t.Fatal("prerelease ordering")
	}
}

func TestPanelInstallerDigest(t *testing.T) {
	const name = "1s-ui-linux-arm64.run"
	tag := "v" + config.GetVersion()
	asset := releaseAsset{Name: name, Size: 123, BrowserDownloadURL: githubAssetURL(panelRepo, tag, name), Digest: "sha256:" + strings.Repeat("a", 64)}
	release := githubRelease{TagName: tag, Assets: []releaseAsset{asset}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/tags/"+tag {
			t.Errorf("unexpected lookup path %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(release)
	}))
	defer server.Close()
	old := panelRepoAPI
	panelRepoAPI = server.URL
	defer func() { panelRepoAPI = old }()
	if pin, err := PanelInstallerDigest(t.Context(), name); err != nil || pin != strings.Repeat("a", 64) {
		t.Fatal(pin, err)
	}
	release.TagName = "v1.9.0"
	if _, err := PanelInstallerDigest(t.Context(), name); err == nil {
		t.Fatal("accepted another version")
	}
	release.TagName = tag
	release.Assets[0].Digest = ""
	if _, err := PanelInstallerDigest(t.Context(), name); err == nil {
		t.Fatal("accepted missing digest")
	}
}
