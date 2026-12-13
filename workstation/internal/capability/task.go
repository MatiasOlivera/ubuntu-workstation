package capability

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

// ErrUnknownTask signals a task name that has no implementation.
var ErrUnknownTask = errors.New("unknown task")

// ErrUnknownSecret signals a credential-sync item outside the secrets map.
var ErrUnknownSecret = errors.New("unknown secret")

// ErrTaskUsage signals malformed arguments to a task verb.
var ErrTaskUsage = errors.New("task usage")

// ErrEmptySecret signals a vault item with no password.
var ErrEmptySecret = errors.New("empty secret")

// Exec describes one external command run by a task capability.
type Exec struct {
	Stdin string
	Env   []string
	Args  []string
	Out   io.Writer
	Err   io.Writer
}

// TaskDeps carries the external operations used by task capabilities. Tests
// replace them to assert the commands a task produces.
type TaskDeps struct {
	Run         func(context.Context, Exec) (string, error)
	LookPath    func(string) (string, error)
	Interactive func(io.Reader) bool
}

type secretSpec struct {
	item    string
	service string
	account string
}

// Item names are not secrets and are safe to commit; values never are.
var secretsMap = []secretSpec{
	{item: "github-mcp-pat", service: "github-mcp", account: "personal-access-token"},
	{item: "KILO_API_KEY", service: "kilo", account: "api-key"},
	{item: "OPENCODE_API_KEY", service: "opencode", account: "api-key"},
	{item: "SOFA_API_KEY", service: "sofa", account: "api-key"},
}

type taskGuardFunc func(context.Context, Registry) (domaintask.GuardResult, error)
type taskApplyGuardFunc func(context.Context, Registry, taskOptions) (domaintask.GuardResult, error)
type taskApplyFunc func(context.Context, Registry, bool, []string) error

type taskOptions struct {
	force bool
	items []string
}

type taskSpec struct {
	name       string
	target     string
	guard      taskGuardFunc
	applyGuard taskApplyGuardFunc
	apply      taskApplyFunc
}

func newTaskSpec(name, target string, guard taskGuardFunc, apply taskApplyFunc) taskSpec {
	return taskSpec{
		name:       name,
		target:     target,
		guard:      guard,
		applyGuard: plainApplyGuard(guard),
		apply:      apply,
	}
}

var taskCatalog = []taskSpec{
	func() taskSpec {
		spec := newTaskSpec("credential-sync", "agent credentials in GNOME Keyring", credentialSyncGuard, credentialSyncApply)
		spec.applyGuard = credentialSyncApplyGuard
		return spec
	}(),
	newTaskSpec("dotfiles", "chezmoi-managed dotfiles", toolGuard("chezmoi", dotfilesVerify), dotfilesApply),
	newTaskSpec("git-identity", "global git identity", gitIdentityGuard, gitIdentityApply),
}

var taskByName = func() map[string]taskSpec {
	byName := make(map[string]taskSpec, len(taskCatalog))
	for _, spec := range taskCatalog {
		byName[spec.name] = spec
	}
	return byName
}()

// Apply makes the named task's target hold, guarding before applying.
func (r Registry) Apply(ctx context.Context, name string, force bool, items ...string) error {
	spec, ok := taskByName[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownTask, name)
	}
	model := domaintask.Task{Name: spec.name, Target: spec.target}.WithRunner(
		func(ctx context.Context, verb string) (domaintask.GuardResult, error) {
			switch verb {
			case "guard":
				return spec.applyGuard(ctx, r, taskOptions{force: force, items: items})
			case "apply":
				if err := spec.apply(ctx, r, force, items); err != nil {
					return "", err
				}
				return domaintask.GuardPresent, nil
			default:
				return "", fmt.Errorf("unknown task verb %q", verb)
			}
		},
	)
	if err := model.Apply(ctx); err != nil {
		return fmt.Errorf("apply %s: %w", name, err)
	}
	return nil
}

func defaultTaskDeps() TaskDeps {
	return TaskDeps{Run: runTaskCommand, LookPath: exec.LookPath, Interactive: isTerminal}
}

func runTaskCommand(ctx context.Context, cmd Exec) (string, error) {
	// #nosec G204 -- task commands come from the capability catalog
	command := exec.CommandContext(ctx, cmd.Args[0], cmd.Args[1:]...)
	command.Stdin = strings.NewReader(cmd.Stdin)
	command.Env = append(os.Environ(), cmd.Env...)
	var stdout, stderr bytes.Buffer
	command.Stdout = io.MultiWriter(&stdout, writerOrDiscard(cmd.Out))
	command.Stderr = io.MultiWriter(&stderr, writerOrDiscard(cmd.Err))
	if err := command.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s: %w: %s", cmd.Args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func writerOrDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}

// isTerminal distinguishes an interactive caller from a phase script's pipes;
// a char device alone would also accept /dev/null.
func isTerminal(in io.Reader) bool {
	file, ok := in.(*os.File)
	if !ok {
		return false
	}
	var termios syscall.Termios
	// #nosec G103 -- tcgetattr needs a termios pointer to test fd 0
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}

func notVerifiable() (domaintask.GuardResult, error) {
	return domaintask.GuardNotVerifiable, nil
}

func missingState() (domaintask.GuardResult, error) {
	return domaintask.GuardMissing, nil
}

func (s secretSpec) present(ctx context.Context, r Registry) (bool, error) {
	_, err := r.taskDeps.Run(ctx, Exec{
		Args: []string{"secret-tool", "lookup", "service", s.service, "account", s.account},
	})
	return err == nil, nil
}

func credentialSyncGuard(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	if _, err := r.taskDeps.LookPath("secret-tool"); err != nil {
		return notVerifiable()
	}
	for _, secret := range secretsMap {
		present, err := secret.present(ctx, r)
		if err != nil {
			return "", err
		}
		if !present {
			return missingState()
		}
	}
	return domaintask.GuardPresent, nil
}

func plainApplyGuard(guard taskGuardFunc) taskApplyGuardFunc {
	return func(ctx context.Context, r Registry, _ taskOptions) (domaintask.GuardResult, error) {
		return guard(ctx, r)
	}
}

func credentialSyncApplyGuard(ctx context.Context, r Registry, opts taskOptions) (domaintask.GuardResult, error) {
	if opts.force {
		return domaintask.GuardMissing, nil
	}
	result, err := credentialSyncGuard(ctx, r)
	if err != nil || result != domaintask.GuardPresent {
		return result, err
	}
	_, err = fmt.Fprintf(r.out, "skip: all %d secret(s) present in keyring\n", len(secretsMap))
	return result, err
}

func credentialSyncApply(ctx context.Context, r Registry, force bool, items []string) error {
	selected, err := selectSecrets(force, items)
	if err != nil {
		return err
	}
	missing, err := missingSecrets(ctx, r, selected, force)
	if err != nil {
		return err
	}
	if !r.taskDeps.Interactive(r.in) {
		return reportPending(r.out, missing)
	}
	return syncVault(ctx, r, missing)
}

func selectSecrets(force bool, items []string) ([]secretSpec, error) {
	if !force {
		if len(items) > 0 {
			return nil, fmt.Errorf("%w: %s requires --force", ErrTaskUsage, items[0])
		}
		return secretsMap, nil
	}
	if len(items) == 0 {
		return secretsMap, nil
	}
	return selectByItems(items)
}

func selectByItems(items []string) ([]secretSpec, error) {
	selected := make([]secretSpec, 0, len(items))
	for _, item := range items {
		secret, ok := findSecret(item)
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownSecret, item)
		}
		selected = append(selected, secret)
	}
	return selected, nil
}

func findSecret(item string) (secretSpec, bool) {
	for _, secret := range secretsMap {
		if secret.item == item {
			return secret, true
		}
	}
	return secretSpec{}, false
}

func missingSecrets(ctx context.Context, r Registry, selected []secretSpec, force bool) ([]secretSpec, error) {
	var missing []secretSpec
	for _, secret := range selected {
		needed, err := secret.isMissing(ctx, r, force)
		if err != nil {
			return nil, err
		}
		if needed {
			missing = append(missing, secret)
		}
	}
	return missing, nil
}

func (s secretSpec) isMissing(ctx context.Context, r Registry, force bool) (bool, error) {
	present, err := s.present(ctx, r)
	if err != nil {
		return false, err
	}
	if present && !force {
		_, err = fmt.Fprintf(r.out, "present: %s\n", s.item)
		return false, err
	}
	return true, nil
}

func reportPending(out io.Writer, missing []secretSpec) error {
	if _, err := fmt.Fprintf(out,
		"pending: %d secret(s) missing from keyring; run 'uw task apply credential-sync --force' in a terminal\n",
		len(missing)); err != nil {
		return err
	}
	for _, secret := range missing {
		if _, err := fmt.Fprintf(out, "  %s %s %s\n", secret.item, secret.service, secret.account); err != nil {
			return err
		}
	}
	return nil
}

func syncVault(ctx context.Context, r Registry, missing []secretSpec) error {
	if _, err := r.taskDeps.LookPath("bw"); err != nil {
		return fmt.Errorf("bw not installed: %w", err)
	}
	status, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "status"}})
	if err != nil {
		return fmt.Errorf("vault status: %w", err)
	}
	state, err := vaultState(status)
	if err != nil {
		return err
	}
	if err := ensureLogin(ctx, r, state); err != nil {
		return err
	}
	env, err := unlockVault(ctx, r)
	if err != nil {
		return err
	}
	if _, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "sync"}, Env: env}); err != nil {
		return errors.Join(fmt.Errorf("could not sync vault; keyring left untouched: %w", err), lockVault(ctx, r, env))
	}
	errs := storeSecrets(ctx, r, missing, env)
	return errors.Join(errs, lockVault(ctx, r, env))
}

func vaultState(raw string) (string, error) {
	var status struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		return "", fmt.Errorf("read vault status: %w", err)
	}
	return status.Status, nil
}

func ensureLogin(ctx context.Context, r Registry, state string) error {
	switch state {
	case "unlocked", "locked":
		return nil
	case "unauthenticated":
		if _, err := fmt.Fprintln(r.out, "vault: not logged in; starting interactive login"); err != nil {
			return err
		}
		if _, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "login"}, Out: r.out, Err: r.errOut}); err != nil {
			return fmt.Errorf("vault login: %w", err)
		}
		return nil
	default:
		return errors.New("cannot read vault status; run bw login first")
	}
}

func unlockVault(ctx context.Context, r Registry) ([]string, error) {
	session, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "unlock", "--raw"}})
	if err != nil {
		return nil, fmt.Errorf("vault unlock: %w", err)
	}
	return []string{"BW_SESSION=" + strings.TrimSpace(session)}, nil
}

func storeSecrets(ctx context.Context, r Registry, missing []secretSpec, env []string) error {
	var errs error
	for _, secret := range missing {
		errs = errors.Join(errs, storeSecret(ctx, r, secret, env))
	}
	return errs
}

func storeSecret(ctx context.Context, r Registry, secret secretSpec, env []string) error {
	value, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "get", "password", secret.item}, Env: env})
	if err != nil || strings.TrimSpace(value) == "" {
		if err == nil {
			err = ErrEmptySecret
		}
		_, writeErr := fmt.Fprintf(r.out, "error: could not sync %s (missing item?)\n", secret.item)
		return errors.Join(writeErr, fmt.Errorf("read %s: %w", secret.item, err))
	}
	_, err = r.taskDeps.Run(ctx, Exec{
		Stdin: value,
		Env:   env,
		Args:  []string{"secret-tool", "store", "--label", secret.item, "service", secret.service, "account", secret.account},
	})
	if err != nil {
		_, writeErr := fmt.Fprintf(r.out, "error: could not sync %s (missing item?)\n", secret.item)
		return errors.Join(writeErr, fmt.Errorf("store %s: %w", secret.item, err))
	}
	_, err = fmt.Fprintf(r.out, "synced: %s\n", secret.item)
	return err
}

func lockVault(ctx context.Context, r Registry, env []string) error {
	_, err := r.taskDeps.Run(ctx, Exec{Args: []string{"bw", "lock"}, Env: env})
	if err != nil {
		return fmt.Errorf("vault lock: %w", err)
	}
	return nil
}

func toolGuard(tool string, verify func(context.Context, Registry) error) taskGuardFunc {
	return func(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
		if _, err := r.taskDeps.LookPath(tool); err != nil {
			return notVerifiable()
		}
		if err := verify(ctx, r); err != nil {
			return missingState()
		}
		return domaintask.GuardPresent, nil
	}
}

func dotfilesSource(r Registry) string {
	if dir := os.Getenv("DOTFILES_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(r.Root, "dotfiles")
}

func dotfilesVerify(ctx context.Context, r Registry) error {
	_, err := r.taskDeps.Run(ctx, Exec{Args: []string{"chezmoi", "verify", "--source", dotfilesSource(r)}})
	return err
}

func dotfilesApply(ctx context.Context, r Registry, _ bool, _ []string) error {
	exec := dotfilesApplyExec(dotfilesSource(r))
	exec.Out, exec.Err = r.out, r.errOut
	_, err := r.taskDeps.Run(ctx, exec)
	return err
}

func dotfilesApplyExec(dir string) Exec {
	return Exec{Args: []string{"chezmoi", "apply", "--force", "--source", dir}}
}

func gitIdentityGuard(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	return toolGuard("git", func(ctx context.Context, r Registry) error {
		for _, key := range []string{"user.name", "user.email"} {
			if _, err := r.taskDeps.Run(ctx, Exec{Args: []string{"git", "config", "--global", "--get", key}}); err != nil {
				return err
			}
		}
		return nil
	})(ctx, r)
}

func identityConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	return filepath.Join(home, ".config", "chezmoi", "chezmoi.toml"), nil
}

func identityValues(r Registry) (string, string, error) {
	name, email := os.Getenv("CHEZMOI_NAME"), os.Getenv("CHEZMOI_EMAIL")
	if name != "" && email != "" {
		return name, email, nil
	}
	promptedName, promptedEmail, err := promptIdentity(r, name == "", email == "")
	if err != nil {
		return "", "", err
	}
	if name == "" {
		name = promptedName
	}
	if email == "" {
		email = promptedEmail
	}
	return name, email, nil
}

func promptIdentity(r Registry, needName, needEmail bool) (string, string, error) {
	reader := bufio.NewReader(r.in)
	name, email := "", ""
	if needName {
		var err error
		if name, err = promptFor(r, reader, "Git name: "); err != nil {
			return "", "", err
		}
	}
	if needEmail {
		var err error
		if email, err = promptFor(r, reader, "Git email: "); err != nil {
			return "", "", err
		}
	}
	return name, email, nil
}

func promptFor(r Registry, reader *bufio.Reader, label string) (string, error) {
	if _, err := fmt.Fprint(r.out, label); err != nil {
		return "", err
	}
	value, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read %s: %w", strings.TrimSuffix(label, ": "), err)
	}
	return strings.TrimRight(value, "\r\n"), nil
}

func writeIdentity(path, name, email string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	body := fmt.Sprintf("[data]\n\tname = %q\n\temail = %q\n", name, email)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func gitIdentityApply(_ context.Context, r Registry, _ bool, _ []string) error {
	path, err := identityConfigPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_, err = fmt.Fprintln(r.out, "skip: git identity already configured")
		return err
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check %s: %w", path, err)
	}
	name, email, err := identityValues(r)
	if err != nil {
		return err
	}
	return writeIdentity(path, name, email)
}
