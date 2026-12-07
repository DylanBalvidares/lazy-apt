package flatpak

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
	"lazy-apt/internal/process"
)

type Runner = execx.Runner

// Manager adapts system-wide Flatpak installations to the common contract.
type Manager struct {
	runner   Runner
	catalog  *Catalog
	lookPath func(string) bool
}

func NewManager(runner Runner) *Manager {
	return &Manager{runner: runner, catalog: NewCatalog(runner), lookPath: execx.CommandExists}
}

func (m *Manager) Source() domain.Source { return domain.SourceFlatpak }

func (m *Manager) Available() bool { return m.lookPath("flatpak") }

func (m *Manager) ListInstalled(ctx context.Context) ([]domain.Package, error) {
	return m.catalog.List(ctx)
}

func (m *Manager) Detail(ctx context.Context, id string) (domain.Package, error) {
	return m.catalog.Detail(ctx, id)
}

func (m *Manager) Supports(op domain.Operation) bool {
	switch op {
	case domain.OpUpgrade, domain.OpRemove, domain.OpPurge, domain.OpRefresh:
		return true
	}
	return false
}

func (m *Manager) OperationLabel(op domain.Operation) string {
	switch op {
	case domain.OpUpgrade:
		return "actualizar"
	case domain.OpRemove:
		return "desinstalar"
	case domain.OpPurge:
		return "desinstalar y borrar datos"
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
		return nil, fmt.Errorf("Flatpak no admite %s", m.OperationLabel(op))
	}
	if op == domain.OpRefresh {
		return execx.Elevate("flatpak", "update", "--system", "--appstream"), nil
	}
	if !validRef(id) {
		return nil, fmt.Errorf("referencia de Flatpak inválida: %q", id)
	}
	switch op {
	case domain.OpUpgrade:
		return execx.Elevate("flatpak", "update", "--system", id), nil
	case domain.OpRemove:
		return execx.Elevate("flatpak", "uninstall", "--system", id), nil
	case domain.OpPurge:
		return execx.Elevate("flatpak", "uninstall", "--system", "--delete-data", id), nil
	}
	return nil, fmt.Errorf("operación desconocida: %q", op)
}

func (m *Manager) Prepare(ctx context.Context, op domain.Operation, id string) error {
	if !m.Supports(op) {
		return fmt.Errorf("Flatpak no admite %s", m.OperationLabel(op))
	}
	if _, err := m.Command(op, id); err != nil {
		return err
	}
	// Flatpak has no status query for in-flight transactions. The lock files
	// are a best-effort check; a miss only means Flatpak reports the conflict.
	busy, err := execx.Busy(ctx, m.runner,
		"/var/lib/flatpak/repo/lock",
		"/var/lib/flatpak/.changed",
	)
	if err != nil {
		return err
	}
	if busy {
		return fmt.Errorf("hay otra operación de Flatpak en curso; inténtalo más tarde")
	}
	return nil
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
