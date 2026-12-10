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
	selected, err := selectReleaseAsset(r, asset)
	if err != nil {
		return Metadata{}, err
	}
	if err := validDownloadURL(selected.BrowserDownloadURL, r.TagName, asset); err != nil {
		return Metadata{}, err
	}
	m := Metadata{Origin: "github", Version: r.TagName, ArtifactName: asset, URL: selected.BrowserDownloadURL}
	if err := releaseIntegrity(r, asset, selected, &m); err != nil {
		return Metadata{}, err
	}
	return m, nil
}

func selectReleaseAsset(r release, asset string) (*releaseAsset, error) {
	if r.TagName == "" {
		return nil, fmt.Errorf("release has no tag")
	}
	return firstAsset(r, asset)
}

func firstAsset(r release, asset string) (*releaseAsset, error) {
	var selected *releaseAsset
	for i := range r.Assets {
		if r.Assets[i].Name == asset {
			if selected != nil {
				return nil, fmt.Errorf("duplicate assets named %s", asset)
			}
			selected = &r.Assets[i]
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("release has no asset named %s", asset)
	}
	return selected, nil
}

func releaseIntegrity(r release, asset string, selected *releaseAsset, m *Metadata) error {
	if selected.Digest != "" {
		algorithm, digest, err := splitDigest(selected.Digest)
		if err != nil {
			return err
		}
		m.Algorithm, m.Digest = algorithm, digest
		return nil
	}
	for i := range r.Assets {
		name := r.Assets[i].Name
		if strings.HasSuffix(name, "checksums.txt") || name == "SHASUMS256.txt" {
			m.Algorithm = "sha256"
			m.ChecksumsURL = r.Assets[i].BrowserDownloadURL
			return nil
		}
	}
	return fmt.Errorf("release has no integrity material for %s", asset)
}

// ParseFormula selects asset from Homebrew's description of a version, URL and
// digest.
func ParseFormula(raw []byte, asset string) (Metadata, error) {
	m := Metadata{Origin: "homebrew", ArtifactName: asset, Algorithm: "sha256"}
	seen := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		applyFormulaLine(&m, seen, asset, line)
	}
	if err := validateFormula(m, seen, asset); err != nil {
		return Metadata{}, err
	}
	return m, nil
}

func applyFormulaLine(m *Metadata, seen map[string]int, asset, line string) {
	matches := formulaValue.FindStringSubmatch(line)
	if matches == nil {
		return
	}
	seen[matches[1]]++
	switch matches[1] {
	case "version":
		m.Version = matches[2]
	case "url":
		if path.Base(matches[2]) == asset {
			m.URL = matches[2]
		}
	case "sha256":
		m.Digest = strings.ToLower(matches[2])
	}
}

func validateFormula(m Metadata, seen map[string]int, asset string) error {
	if seen["version"] != 1 || m.URL == "" || seen["sha256"] != 1 {
		return fmt.Errorf("formula has no unique version, URL and digest for %s", asset)
	}
	if !digestPattern.MatchString(m.Digest) || len(m.Digest) != 64 {
		return fmt.Errorf("invalid formula digest")
	}
	if !strings.Contains(m.URL, "/"+m.Version+"/"+asset) {
		return fmt.Errorf("formula URL does not match version and asset")
	}
	return nil
}

// ParseManifest selects asset from the publisher's own manifest.
func ParseManifest(raw []byte, asset string) (Metadata, error) {
	var mf manifest
	if err := json.Unmarshal(raw, &mf); err != nil {
		return Metadata{}, fmt.Errorf("invalid publisher manifest: %w", err)
	}
	if err := validateManifest(mf, asset); err != nil {
		return Metadata{}, err
	}
	algorithm, digest, err := manifestDigest(mf, asset)
	if err != nil {
		return Metadata{}, err
	}
	return Metadata{
		Origin:       "publisher",
		Version:      mf.Version,
		ArtifactName: asset,
		URL:          mf.URL,
		Algorithm:    algorithm,
		Digest:       digest,
	}, nil
}

func validateManifest(mf manifest, asset string) error {
	if mf.Version == "" || path.Base(mf.URL) != asset {
		return fmt.Errorf("manifest has no version or URL for %s", asset)
	}
	if !strings.HasPrefix(mf.URL, "https://") {
		return fmt.Errorf("manifest URL is not https")
	}
	return nil
}

func manifestDigest(mf manifest, asset string) (string, string, error) {
	if mf.SHA512 != "" {
		return validManifestDigest(mf.SHA512, 128, "sha512")
	}
	if mf.SHA256 != "" {
		return validManifestDigest(mf.SHA256, 64, "sha256")
	}
	return "", "", fmt.Errorf("manifest has no digest for %s", asset)
}

func validManifestDigest(value string, want int, algorithm string) (string, string, error) {
	if !digestPattern.MatchString(value) || len(value) != want {
		return "", "", fmt.Errorf("invalid manifest %s", algorithm)
	}
	return algorithm, strings.ToLower(value), nil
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
