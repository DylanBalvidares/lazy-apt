package apt

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"lazy-apt/internal/domain"
)

type APTOperations struct{ runner CommandRunner }

func NewOperations(runner CommandRunner) *APTOperations { return &APTOperations{runner: runner} }

func (o *APTOperations) Arguments(op domain.Operation, name string) ([]string, error) {
	if op == domain.OpUpdate {
		return []string{"update"}, nil
	}
	if !validPackageName(name) {
		return nil, fmt.Errorf("nombre de paquete inválido: %q", name)
	}
	switch op {
	case domain.OpInstall:
		return []string{"install", name}, nil
	case domain.OpUpgrade:
		return []string{"install", "--only-upgrade", name}, nil
	case domain.OpRemove:
		return []string{"remove", name}, nil
	case domain.OpPurge:
		return []string{"purge", name}, nil
	default:
		return nil, fmt.Errorf("operación desconocida: %q", op)
	}
}

func (o *APTOperations) Busy(ctx context.Context) (bool, error) {
	_, err := o.runner.Run(ctx, "fuser", "-s", "/var/lib/dpkg/lock-frontend", "/var/lib/dpkg/lock", "/var/lib/apt/lists/lock")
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
	// fuser is optional on minimal systems; apt-get still performs its own lock check.
	return false, nil
}
