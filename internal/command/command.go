package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/MatiasOlivera/ubuntu-workstation/internal/resolve"
)

const usage = `Usage: ubuntu-workstation <command>

Commands:
  install          Run the install phase
  post-install     Run the post-install phase
  artifact resolve Show the artifact selected from metadata
  help             Show this help
`

type Context struct {
	Exe    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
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
	case "install", "post-install":
		return runPhase(c, args)
	case "artifact":
		if len(args) != 4 || args[1] != "resolve" {
			fmt.Fprint(c.Stderr, usage)
			return 2
		}
		return artifactResolve(c, args[2], args[3])
	default:
		fmt.Fprint(c.Stderr, usage)
		return 2
	}
}

func runPhase(c Context, args []string) int {
	phase := args[0]
	script := filepath.Join(filepath.Dir(c.Exe), "setup", phase+".sh")
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintf(c.Stderr, "error: cannot find phase script %s\n", script)
		return 1
	}
	cmd := exec.Command("/bin/bash", append([]string{script}, args[1:]...)...)
	cmd.Stdin = c.Stdin
	cmd.Stdout = c.Stdout
	cmd.Stderr = c.Stderr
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

func artifactResolve(c Context, path, asset string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(c.Stderr, "error: artifact resolve: %v\n", err)
		return 1
	}
	a, i, err := resolve.FromGitHubRelease(raw, asset)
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
