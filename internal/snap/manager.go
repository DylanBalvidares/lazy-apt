package snap

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
	"lazy-apt/internal/process"
)

type Runner = execx.Runner

// Manager adapts system-wide Snap installations to the common contract.
type Manager struct {
	runner   Runner
	catalog  *Catalog
	lookPath func(string) bool
}

func NewManager(runner Runner) *Manager {
	return &Manager{runner: runner, catalog: NewCatalog(runner), lookPath: execx.CommandExists}
}

func (m *Manager) Source() domain.Source { return domain.SourceSnap }

func (m *Manager) Available() bool { return m.lookPath("snap") }

func (m *Manager) ListInstalled(ctx context.Context) ([]domain.Package, error) {
	return m.catalog.List(ctx)
}

func (m *Manager) Detail(ctx context.Context, id string) (domain.Package, error) {
	return m.catalog.Detail(ctx, id)
}

func (m *Manager) Supports(op domain.Operation) bool {
	switch op {
	case domain.OpUpgrade, domain.OpRemove, domain.OpPurge:
		return true
	}
	return false
}

func (m *Manager) OperationLabel(op domain.Operation) string {
	switch op {
	case domain.OpUpgrade:
		return "actualizar"
	case domain.OpRemove:
		return "eliminar (con snapshot)"
	case domain.OpPurge:
		return "eliminar sin snapshot"
	case domain.OpRefresh:
		return "refrescar metadatos"
	default:
		return op.String()
	}
}

func (m *Manager) Risk(pkg domain.Package, op domain.Operation) domain.Risk {
	return assessRisk(pkg, op)
}

func (m *Manager) Command(op domain.Operation, id string) ([]string, error) {
	if !m.Supports(op) {
		return nil, fmt.Errorf("Snap no admite %s", m.OperationLabel(op))
	}
	if !validName(id) {
		return nil, fmt.Errorf("nombre de snap inválido: %q", id)
	}
	switch op {
	case domain.OpUpgrade:
		return execx.Elevate("snap", "refresh", id), nil
	case domain.OpRemove:
		return execx.Elevate("snap", "remove", id), nil
	case domain.OpPurge:
		return execx.Elevate("snap", "remove", "--purge", id), nil
	}
	return nil, fmt.Errorf("operación desconocida: %q", op)
}

func (m *Manager) Prepare(ctx context.Context, op domain.Operation, id string) error {
	if !m.Supports(op) {
		return fmt.Errorf("Snap no admite %s", m.OperationLabel(op))
	}
	if _, err := m.Command(op, id); err != nil {
		return err
	}
	busy, err := m.busy(ctx)
	if err != nil {
		return err
	}
	if busy {
		return fmt.Errorf("hay otra operación de snap en curso; inténtalo más tarde")
	}
	return nil
}

// busy inspects `snap changes`; snapd serializes changes itself, so a false
// negative only means snapd reports the conflict when the operation starts.
func (m *Manager) busy(ctx context.Context) (bool, error) {
	output, err := m.runner.Run(ctx, "snap", "changes")
	if err != nil {
		return false, nil
	}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 2 && fields[1] == "Doing" {
			return true, nil
		}
	}
	return false, nil
}

func (m *Manager) Start(_ context.Context, op domain.Operation, id string) (domain.Process, error) {
	argv, err := m.Command(op, id)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return process.Start(cmd, Translator{})
}
