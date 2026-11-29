package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const usage = `Usage: ubuntu-workstation <command>

Commands:
  install       Run the install phase
  post-install  Run the post-install phase
  help          Show this help
`

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot locate executable: %v\n", err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], exe, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, exe string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	switch args[0] {
	case "help":
		if len(args) != 1 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		fmt.Fprint(stdout, usage)
		return 0
	case "install", "post-install":
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}

	phase := args[0]
	script := filepath.Join(filepath.Dir(exe), "setup", phase+".sh")
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintf(stderr, "error: cannot find phase script %s\n", script)
		return 1
	}

	// The scripts need not be executable; the absolute path avoids PATH lookup.
	cmd := exec.Command("/bin/bash", append([]string{script}, args[1:]...)...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if code := exitErr.ExitCode(); code >= 0 {
				return code
			}
			// A signal has no exit code; report a plain failure instead.
			return 1
		}
		fmt.Fprintf(stderr, "error: cannot run phase script %s: %v\n", script, err)
		return 1
	}
	return 0
}
