// Package execx contains process helpers shared by the package adapters.
package execx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// Runner runs external commands. Adapters receive one so tests can stub output.
type Runner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

// OSRunner executes real system commands with a stable C locale.
type OSRunner struct{}

func NewOSRunner() OSRunner { return OSRunner{} }

func (OSRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.CombinedOutput()
}

// Elevate prefixes argv with sudo when the current process is not root.
func Elevate(program string, args ...string) []string {
	if os.Geteuid() == 0 {
		return append([]string{program}, args...)
	}
	return append([]string{"sudo", "--", program}, args...)
}

// Line renders argv for display, quoting arguments containing spaces.
func Line(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		if strings.ContainsAny(arg, " \t") {
			quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
			continue
		}
		quoted[i] = arg
	}
	return strings.Join(quoted, " ")
}

// CommandExists reports whether name is available in PATH.
func CommandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// Busy reports whether any of the lock files is held by a live process.
// fuser is optional: when it is missing the manager performs its own locking.
func Busy(ctx context.Context, runner Runner, paths ...string) (bool, error) {
	args := append([]string{"-s"}, paths...)
	_, err := runner.Run(ctx, "fuser", args...)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if exitErr.ExitCode() == 1 {
			return false, nil
		}
		return true, nil
	}
	return false, nil
}
