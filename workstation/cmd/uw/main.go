// Command uw runs the workstation install phases and capability commands.
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/command"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		if _, writeErr := fmt.Fprintf(os.Stderr, "error: cannot locate executable: %v\n", err); writeErr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], exe, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, exe string, stdin io.Reader, stdout, stderr io.Writer) int {
	return command.Dispatch(context.Background(), command.Context{
		Exe:    exe,
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}, args)
}
