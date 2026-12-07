package apt

import (
	"context"
	"fmt"

	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
)

// arguments returns apt-get arguments for an operation. No -y is added: the
// operation window keeps a PTY so apt can ask interactive questions.
func arguments(op domain.Operation, name string) ([]string, error) {
	if op == domain.OpRefresh {
		return []string{"update"}, nil
	}
	if !validPackageName(name) {
		return nil, fmt.Errorf("nombre de paquete inválido: %q", name)
	}
	switch op {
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

func busy(ctx context.Context, runner CommandRunner) (bool, error) {
	return execx.Busy(ctx, runner,
		"/var/lib/dpkg/lock-frontend",
		"/var/lib/dpkg/lock",
		"/var/lib/apt/lists/lock",
	)
}

func (m *Manager) OperationLabel(op domain.Operation) string {
	switch op {
	case domain.OpUpgrade:
		return "actualizar"
	case domain.OpRemove:
		return "eliminar"
	case domain.OpPurge:
		return "purgar"
	case domain.OpRefresh:
		return "refrescar índices"
	default:
		return op.String()
	}
}
