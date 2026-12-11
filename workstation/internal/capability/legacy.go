package capability

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
)

const checkerSource = "source \"$1\"\n\"$2\""

var checkerName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func legacyCheck(ctx context.Context, root, capability, checker string) (string, error) {
	if !checkerName.MatchString(checker) {
		return "", fmt.Errorf("%w: %q", ErrInvalidChecker, checker)
	}
	script := scriptPath(root, capability)
	// #nosec G204 -- script and checker come from repository-owned manifests
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", checkerSource, "uw-check", script, checker)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func scriptPath(root, capability string) string {
	name := filepath.Base(capability) + ".sh"
	return filepath.Join(root, "provision", capability, name)
}
