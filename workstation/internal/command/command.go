// Package command parses CLI arguments and dispatches them to the phase
// runners and domain packages.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/app"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/dependency"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/resolve"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

const usage = `Usage: uw <command>

Commands:
  install          Run the install phase
  post-install     Run the post-install phase
  dependency install Satisfy declared dependencies
  artifact resolve Show the artifact selected from metadata
  v2-install       Run the install phase through the new contract path
  help             Show this help
`

// Context carries the streams, injected fetch, tasks and environment for one
// command invocation.
type Context struct {
	Exe    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Fetch  func(context.Context, string) ([]byte, error)
	Tasks  []task.Task
	Env    []string
}

type resolved struct {
	FileName       string `json:"file_name"`
	Version        string `json:"version"`
	DownloadURL    string `json:"download_url"`
	Algorithm      string `json:"algorithm"`
	Digest         string `json:"digest"`
	MaterialSource string `json:"material_source"`
	MaterialURL    string `json:"material_url,omitempty"`
}

// Dispatch runs the command named by args and returns its exit status.
func Dispatch(ctx context.Context, c Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(c.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help":
		if len(args) != 1 {
			fmt.Fprint(c.Stderr, usage)
			return 2
		}
		fmt.Fprint(c.Stdout, usage)
		return 0
	case "install":
		if code := dependencyInstall(ctx, c); code != 0 {
			return code
		}
		c.Env = append(c.Env, "UW_DEPENDENCIES_SATISFIED=1")
		return runPhase(ctx, c, args)
	case "post-install":
		return runPhase(ctx, c, args)
	case "dependency":
		if len(args) != 2 || args[1] != "install" {
			fmt.Fprint(c.Stderr, usage)
			return 2
		}
		return dependencyInstall(ctx, c)
	case "artifact":
		if len(args) != 4 || args[1] != "resolve" {
			fmt.Fprint(c.Stderr, usage)
			return 2
		}
		return artifactResolve(c, args[2], args[3])
	case "v2-install":
		if len(args) != 5 {
			fmt.Fprint(c.Stderr, usage)
			return 2
		}
		return v2Install(ctx, c, args[1], args[2], args[3], args[4])
	default:
		fmt.Fprint(c.Stderr, usage)
		return 2
	}
}

func runPhase(ctx context.Context, c Context, args []string) int {
	phase := args[0]
	script := filepath.Join(filepath.Dir(c.Exe), "provision", phase+".sh")
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintf(c.Stderr, "error: cannot find phase script %s\n", script)
		return 1
	}
	// #nosec G204 -- the phase script path comes from the provision tree
	cmd := exec.CommandContext(ctx, "/bin/bash", append([]string{script}, args[1:]...)...)
	cmd.Stdin = c.Stdin
	cmd.Stdout = c.Stdout
	cmd.Stderr = c.Stderr
	cmd.Env = append(os.Environ(), c.Env...)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if code := exitErr.ExitCode(); code >= 0 {
				return code
			}
			return 1
		}
		fmt.Fprintf(c.Stderr, "error: cannot run phase script %s: %v\n", script, err)
		return 1
	}
	return 0
}

func dependencyInstall(ctx context.Context, c Context) int {
	root := filepath.Dir(c.Exe)
	targets, err := dependency.Resolve(root)
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: dependency install: %v\n", err)
		return 1
	}
	for _, target := range targets {
		var rel, verb string
		switch target.Kind {
		case dependency.PackageKind:
			rel = filepath.Join("provision", "package", target.Name, target.Name+".sh")
			verb = "install"
		case dependency.ApplicationKind:
			rel = filepath.Join("provision", "application", target.Name, target.Name+".sh")
			verb = "install"
		case dependency.RepositoryKind:
			rel = filepath.Join("provision", "repository", target.Name, target.Name+".sh")
			verb = "register"
		}
		leaf := filepath.Join(root, rel)
		// #nosec G204 -- the installer path comes from a dependency declaration
		cmd := exec.CommandContext(ctx, "/bin/bash", leaf, verb)
		cmd.Stdin = c.Stdin
		cmd.Stdout = c.Stdout
		cmd.Stderr = c.Stderr
		cmd.Env = append(os.Environ(), c.Env...)
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				if code := exitErr.ExitCode(); code >= 0 {
					return code
				}
				return 1
			}
			fmt.Fprintf(c.Stderr, "error: cannot run dependency installer %s: %v\n", leaf, err)
			return 1
		}
	}
	return 0
}

func artifactResolve(c Context, path, asset string) int {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: artifact resolve: %v\n", err)
		return 1
	}
	a, i, _, err := resolve.FromGitHubRelease(raw, asset)
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: artifact resolve: %v\n", err)
		return 1
	}
	out := resolved{
		FileName:       a.FileName,
		Version:        a.Version,
		DownloadURL:    a.DownloadURL,
		Algorithm:      i.Algorithm,
		Digest:         i.Digest,
		MaterialSource: i.MaterialSource,
		MaterialURL:    i.MaterialURL,
	}
	if err := json.NewEncoder(c.Stdout).Encode(out); err != nil {
		fmt.Fprintf(c.Stderr, "error: artifact resolve: %v\n", err)
		return 1
	}
	return 0
}

func v2Install(ctx context.Context, c Context, metaPath, asset, location, versionCommand string) int {
	raw, err := os.ReadFile(filepath.Clean(metaPath))
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
		return 1
	}
	a, i, cf, err := resolve.FromGitHubRelease(raw, asset)
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
		return 1
	}

	application := app.Application{
		Name:            a.FileName,
		Method:          app.MethodVerifiedArtifact,
		TargetVersion:   a.Version,
		InstallLocation: location,
		VersionCommand:  versionCommand,
	}.WithRunner(func(ctx context.Context, name string, args ...string) (string, error) {
		switch name {
		case "version":
			// #nosec G204 -- the version command is declared in the release metadata call
			out, err := exec.CommandContext(ctx, "sh", "-c", versionCommand).Output()
			return strings.TrimSpace(string(out)), err
		case "stage":
			// #nosec G306 -- the staged artifact must be executable after the rename
			return "", os.WriteFile(location+".stage", []byte(args[0]), 0o755)
		case "replace":
			return "", os.Rename(location+".stage", location)
		default:
			return "", fmt.Errorf("unknown operation %s", name)
		}
	})
	if version, err := application.Version(ctx); err == nil {
		fmt.Fprintf(c.Stdout, "skip: %s already installed (%s)\n", a.FileName, version)
		return 0
	}

	artifactBytes, material, err := fetchBoth(ctx, c, a.DownloadURL, i.MaterialURL)
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
		return 1
	}
	if i.MaterialSource == "checksums" {
		digest, err := cf.ResolveDigest(material, i.AssetName)
		if err != nil {
			fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
			return 1
		}
		i.Digest = digest
	}
	if err := i.Verify(artifactBytes); err != nil {
		fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
		return 1
	}
	if err := application.Install(ctx, artifactBytes); err != nil {
		fmt.Fprintf(c.Stderr, "error: v2-install: %v\n", err)
		return 1
	}
	for _, task := range c.Tasks {
		if err := task.Apply(ctx); err != nil {
			fmt.Fprintf(c.Stderr, "error: v2-install: task: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(c.Stdout, "installed: %s %s\n", a.FileName, a.Version)
	return 0
}

type fetched struct {
	url  string
	data []byte
	err  error
}

func fetchBoth(ctx context.Context, c Context, artifactURL, materialURL string) ([]byte, []byte, error) {
	urls := []string{artifactURL}
	if materialURL != "" {
		urls = append(urls, materialURL)
	}
	results := make(chan fetched, len(urls))
	for _, url := range urls {
		go func(url string) {
			data, err := fetch(ctx, c, url)
			results <- fetched{url: url, data: data, err: err}
		}(url)
	}
	var artifactBytes, material []byte
	for range urls {
		got := <-results
		if got.err != nil {
			return nil, nil, got.err
		}
		if got.url == artifactURL {
			artifactBytes = got.data
		} else {
			material = got.data
		}
	}
	return artifactBytes, material, nil
}

func fetch(ctx context.Context, c Context, url string) ([]byte, error) {
	if c.Fetch != nil {
		return c.Fetch(ctx, url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
