package apt

import (
	"context"
	"os"
	"os/exec"
)

// CommandRunner isolates system processes from parsers and business rules.
type CommandRunner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type OSRunner struct{}

func NewOSRunner() OSRunner { return OSRunner{} }

func (OSRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.CombinedOutput()
}
