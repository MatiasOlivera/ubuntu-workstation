// Package metadata parses the description fetched before an artifact, in its
// GitHub release, Homebrew formula and publisher manifest forms.
package metadata

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// Metadata is the description fetched before an artifact, with its origin and
// integrity material.
type Metadata struct {
	Origin       string
	Version      string
	ArtifactName string
	URL          string
	Algorithm    string
	Digest       string
	ChecksumsURL string
}

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

type release struct {
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

type manifest struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	SHA512  string `json:"sha512"`
}

var (
	digestPattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	formulaValue  = regexp.MustCompile(`^\s*(version|url|sha256)\s+"([^"]+)"\s*$`)
)

// ParseGitHubRelease selects asset from GitHub's description of a release and
// its assets.
func ParseGitHubRelease(raw []byte, asset string) (Metadata, error) {
	var r release
	if err := json.Unmarshal(raw, &r); err != nil {
		return Metadata{}, fmt.Errorf("invalid release metadata: %w", err)
	}
	if r.TagName == "" {
		return Metadata{}, fmt.Errorf("release has no tag")
	}
	var selected *releaseAsset
	for i := range r.Assets {
		if r.Assets[i].Name == asset {
			if selected != nil {
				return Metadata{}, fmt.Errorf("duplicate assets named %s", asset)
			}
			selected = &r.Assets[i]
		}
	}
	if selected == nil {
		return Metadata{}, fmt.Errorf("release has no asset named %s", asset)
	}
	if err := validDownloadURL(selected.BrowserDownloadURL, r.TagName, asset); err != nil {
		return Metadata{}, err
	}
	m := Metadata{Origin: "github", Version: r.TagName, ArtifactName: asset, URL: selected.BrowserDownloadURL}
	if selected.Digest != "" {
		algorithm, digest, err := splitDigest(selected.Digest)
		if err != nil {
			return Metadata{}, err
		}
		m.Algorithm, m.Digest = algorithm, digest
		return m, nil
	}
	for i := range r.Assets {
		name := r.Assets[i].Name
		if strings.HasSuffix(name, "checksums.txt") || name == "SHASUMS256.txt" {
			m.Algorithm = "sha256"
			m.ChecksumsURL = r.Assets[i].BrowserDownloadURL
			return m, nil
		}
	}
	return Metadata{}, fmt.Errorf("release has no integrity material for %s", asset)
}

// ParseFormula selects asset from Homebrew's description of a version, URL and
// digest.
func ParseFormula(raw []byte, asset string) (Metadata, error) {
	m := Metadata{Origin: "homebrew", ArtifactName: asset, Algorithm: "sha256"}
	seen := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		matches := formulaValue.FindStringSubmatch(line)
		if matches == nil {
			continue
		}
		seen[matches[1]]++
		switch matches[1] {
		case "version":
			m.Version = matches[2]
		case "url":
			if path.Base(matches[2]) != asset {
				continue
			}
			m.URL = matches[2]
		case "sha256":
			m.Digest = strings.ToLower(matches[2])
		}
	}
	if seen["version"] != 1 || m.URL == "" || seen["sha256"] != 1 {
		return Metadata{}, fmt.Errorf("formula has no unique version, URL and digest for %s", asset)
	}
	if !digestPattern.MatchString(m.Digest) || len(m.Digest) != 64 {
		return Metadata{}, fmt.Errorf("invalid formula digest")
	}
	if !strings.Contains(m.URL, "/"+m.Version+"/"+asset) {
		return Metadata{}, fmt.Errorf("formula URL does not match version and asset")
	}
	return m, nil
}

// ParseManifest selects asset from the publisher's own manifest.
func ParseManifest(raw []byte, asset string) (Metadata, error) {
	var mf manifest
	if err := json.Unmarshal(raw, &mf); err != nil {
		return Metadata{}, fmt.Errorf("invalid publisher manifest: %w", err)
	}
	if mf.Version == "" || path.Base(mf.URL) != asset {
		return Metadata{}, fmt.Errorf("manifest has no version or URL for %s", asset)
	}
	if !strings.HasPrefix(mf.URL, "https://") {
		return Metadata{}, fmt.Errorf("manifest URL is not https")
	}
	m := Metadata{Origin: "publisher", Version: mf.Version, ArtifactName: asset, URL: mf.URL}
	if mf.SHA512 != "" {
		if !digestPattern.MatchString(mf.SHA512) || len(mf.SHA512) != 128 {
			return Metadata{}, fmt.Errorf("invalid manifest sha512")
		}
		m.Algorithm, m.Digest = "sha512", strings.ToLower(mf.SHA512)
		return m, nil
	}
	if mf.SHA256 != "" {
		if !digestPattern.MatchString(mf.SHA256) || len(mf.SHA256) != 64 {
			return Metadata{}, fmt.Errorf("invalid manifest sha256")
		}
		m.Algorithm, m.Digest = "sha256", strings.ToLower(mf.SHA256)
		return m, nil
	}
	return Metadata{}, fmt.Errorf("manifest has no digest for %s", asset)
}

func splitDigest(value string) (string, string, error) {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 || (parts[0] != "sha256" && parts[0] != "sha512") {
		return "", "", fmt.Errorf("unsupported digest %q", value)
	}
	want := 64
	if parts[0] == "sha512" {
		want = 128
	}
	if !digestPattern.MatchString(parts[1]) || len(parts[1]) != want {
		return "", "", fmt.Errorf("invalid digest %q", value)
	}
	return parts[0], strings.ToLower(parts[1]), nil
}

func validDownloadURL(raw, tag, asset string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return fmt.Errorf("untrusted download URL %q", raw)
	}
	if !strings.Contains(u.Path, "/releases/download/"+tag+"/") || path.Base(u.Path) != asset {
		return fmt.Errorf("download URL does not match release and asset")
	}
	return nil
}
