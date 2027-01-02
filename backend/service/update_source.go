package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
)

const updateSourceKey = "updateSource"

var panelRepoAPI = "https://api.github.com/repos/" + panelRepo
var branchName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(/[a-zA-Z0-9_][a-zA-Z0-9_.-]*)*$`)
var assetDigest = regexp.MustCompile(`^sha256:[0-9a-fA-F]{64}$`)

func validBranch(name string) bool {
	if len(name) > 128 || name == "HEAD" || !branchName.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func validUpdateSource(source string) bool {
	name, ok := strings.CutPrefix(source, "branch:")
	return source == "stable" || source == "preview" || (ok && validBranch(name))
}

func panelUpdateSource() (string, error) {
	if database.GetDB() == nil {
		return "stable", nil
	}
	source, err := (&SettingService{}).getString(updateSourceKey)
	if err != nil {
		return "", err
	}
	if !validUpdateSource(source) {
		return "", errors.New("invalid panel update source")
	}
	return source, nil
}

func panelAPIGet(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, panelRepoAPI+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "1s-ui-version-check")
	resp, err := panelHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub %s: %s", strings.SplitN(path, "?", 2)[0], resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}

func (s *UpdateService) Branches() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), githubLookupTimeout)
	defer cancel()
	var rows []struct {
		Name string `json:"name"`
	}
	if err := panelAPIGet(ctx, "/branches?per_page=100", &rows); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		if validBranch(r.Name) {
			names = append(names, r.Name)
		}
	}
	return names, nil
}

// Check the tag's actual commit. A release's target_commitish may be a
// default branch name or a SHA and need not describe the published tag.
func branchTags(ctx context.Context, name string) (map[string]bool, error) {
	type commit struct {
		SHA string `json:"sha"`
	}
	var ref struct {
		Name   string `json:"name"`
		Commit commit `json:"commit"`
	}
	if err := panelAPIGet(ctx, "/branches/"+url.PathEscape(name), &ref); err != nil {
		return nil, err
	}
	if ref.Name != name || ref.Commit.SHA == "" {
		return nil, errors.New("branch has changed or was renamed")
	}
	var commits []commit
	if err := panelAPIGet(ctx, "/commits?per_page=100&sha="+url.QueryEscape(ref.Commit.SHA), &commits); err != nil {
		return nil, err
	}
	history := map[string]bool{}
	for _, c := range commits {
		if c.SHA != "" {
			history[c.SHA] = true
		}
	}
	var tags []struct {
		Name   string `json:"name"`
		Commit commit `json:"commit"`
	}
	if err := panelAPIGet(ctx, "/tags?per_page=100", &tags); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, t := range tags {
		if history[t.Commit.SHA] {
			allowed[t.Name] = true
		}
	}
	return allowed, nil
}

func fetchPanelSource(source string) (githubRelease, error) {
	if !validUpdateSource(source) {
		return githubRelease{}, errors.New("invalid panel update source")
	}
	if source == "stable" {
		return fetchLatestPanelRelease()
	}
	ctx, cancel := context.WithTimeout(context.Background(), githubLookupTimeout)
	defer cancel()
	var tags map[string]bool
	if name, ok := strings.CutPrefix(source, "branch:"); ok {
		var err error
		if tags, err = branchTags(ctx, name); err != nil {
			return githubRelease{}, err
		}
	}
	var releases []githubRelease
	if err := panelAPIGet(ctx, "/releases?per_page=100", &releases); err != nil {
		return githubRelease{}, err
	}
	var best githubRelease
	for _, r := range releases {
		if r.Draft || !validVersion(r.TagName) || (tags != nil && !tags[r.TagName]) {
			continue
		}
		cmp := compareVersions(r.TagName, best.TagName)
		if best.TagName == "" || cmp > 0 || cmp == 0 && best.Prerelease && !r.Prerelease {
			best = r
		}
	}
	if best.TagName == "" {
		return best, errors.New("no matching published release in the recent branch history")
	}
	best.HTMLURL = githubWebBase + "/" + panelRepo + "/releases/tag/" + url.PathEscape(best.TagName)
	return best, nil
}

// Never install a moving branch, a source archive, or unverified preview assets.
func verifiedPanelAsset(r githubRelease, a releaseAsset) bool {
	return a.Name != "" && a.Size > 0 && assetDigest.MatchString(a.Digest) &&
		a.BrowserDownloadURL == githubAssetURL(panelRepo, r.TagName, a.Name)
}

// PanelInstallerDigest accepts only the exact tagged release's GitHub asset
// metadata. A mirror may supply the file but never its expected digest.
func PanelInstallerDigest(parent context.Context, name string) (string, error) {
	tag := "v" + config.GetVersion()
	ctx, cancel := context.WithTimeout(parent, githubLookupTimeout)
	defer cancel()
	var r githubRelease
	if err := panelAPIGet(ctx, "/releases/tags/"+url.PathEscape(tag), &r); err != nil {
		return "", err
	}
	if r.TagName == tag && !r.Draft {
		for _, a := range r.Assets {
			if a.Name == name && verifiedPanelAsset(r, a) {
				return strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:")), nil
			}
		}
	}
	return "", errors.New("no verified installer for this version and architecture")
}

func (s *UpdateService) Current() (VersionInfo, error) {
	source, err := panelUpdateSource()
	return VersionInfo{Source: source, Current: config.GetVersion(), Update: snapshotUpdateStatus()}, err
}

func checkPanelSource(source string) (VersionInfo, githubRelease, error) {
	r, err := fetchPanelSource(source)
	if err != nil {
		return VersionInfo{Source: source, Current: config.GetVersion(), Update: snapshotUpdateStatus()}, r, err
	}
	info := buildVersionInfo(r)
	info.Source = source
	info.Prerelease = r.Prerelease
	asset, web := linuxReleaseAsset(r), releaseFrontendAsset(r)
	if source != "stable" && (!verifiedPanelAsset(r, asset) || frontendInstalled() && !verifiedPanelAsset(r, web)) {
		info.CanUpdate = false
		info.AssetAvailable = false
		info.Capability = "A matching release with SHA-256 for this platform and web UI is required"
	}
	info.CheckID = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{source, r.TagName, r.PublishedAt, asset.Digest, web.Digest}, "|"))))
	return info, r, nil
}
