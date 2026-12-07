package apt

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
	"lazy-apt/internal/process"
)

// Manager adapts APT and dpkg to the common Manager contract.
type Manager struct {
	runner   CommandRunner
	catalog  *APTCatalog
	lookPath func(string) bool
}

func NewManager(runner CommandRunner) *Manager {
	return &Manager{runner: runner, catalog: NewCatalog(runner), lookPath: execx.CommandExists}
}

func (m *Manager) Source() domain.Source { return domain.SourceAPT }

func (m *Manager) Available() bool { return m.lookPath("dpkg-query") }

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

func (m *Manager) Risk(pkg domain.Package, op domain.Operation) domain.Risk {
	return assessRisk(pkg, op)
}

func (m *Manager) Command(op domain.Operation, id string) ([]string, error) {
	args, err := arguments(op, id)
	if err != nil {
		return nil, err
	}
	return execx.Elevate("apt-get", args...), nil
}

func (m *Manager) Prepare(ctx context.Context, op domain.Operation, id string) error {
	if op != domain.OpRefresh && id == "" {
		return fmt.Errorf("selecciona un paquete")
	}
	if !m.Supports(op) {
		return fmt.Errorf("APT no admite %s", op)
	}
	if _, err := m.Command(op, id); err != nil {
		return err
	}
	locked, err := busy(ctx, m.runner)
	if err != nil {
		return err
	}
	if locked {
		return fmt.Errorf("hay otra operación APT/dpkg en curso; inténtalo más tarde")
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
