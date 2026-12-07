package service

import (
	"context"
	"fmt"

	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
)

// SourceState reports whether a manager could contribute to the catalog.
type SourceState struct {
	Source    domain.Source
	Available bool
	Err       string
}

// Snapshot is the result of one catalog load.
type Snapshot struct {
	Packages []domain.Package
	Index    *Index
	Sources  []SourceState
}

// Service aggregates every configured manager and resolves operations by
// package source.
type Service struct {
	managers map[domain.Source]domain.Manager
	order    []domain.Source
}

func New(managers ...domain.Manager) *Service {
	svc := &Service{managers: make(map[domain.Source]domain.Manager, len(managers))}
	for _, manager := range managers {
		if manager == nil {
			continue
		}
		svc.managers[manager.Source()] = manager
	}
	for _, source := range domain.Sources {
		if _, ok := svc.managers[source]; ok {
			svc.order = append(svc.order, source)
		}
	}
	return svc
}

// Sources returns the configured managers in presentation order.
func (s *Service) Sources() []domain.Source { return s.order }

func (s *Service) Available(source domain.Source) bool {
	manager, ok := s.managers[source]
	return ok && manager.Available()
}

// DefaultSource returns the first available manager, preferring APT.
func (s *Service) DefaultSource() domain.Source {
	for _, source := range s.order {
		if s.managers[source].Available() {
			return source
		}
	}
	return ""
}

// Load never fails as a whole: a missing or broken manager is reported in
// Sources and the remaining managers still load.
func (s *Service) Load(ctx context.Context) Snapshot {
	snapshot := Snapshot{Sources: make([]SourceState, 0, len(s.order))}
	packages := make([]domain.Package, 0, 256)
	for _, source := range s.order {
		manager := s.managers[source]
		state := SourceState{Source: source}
		if !manager.Available() {
			snapshot.Sources = append(snapshot.Sources, state)
			continue
		}
		state.Available = true
		listed, err := manager.ListInstalled(ctx)
		if err != nil {
			state.Err = err.Error()
			snapshot.Sources = append(snapshot.Sources, state)
			continue
		}
		packages = append(packages, listed...)
		snapshot.Sources = append(snapshot.Sources, state)
	}
	snapshot.Packages = packages
	snapshot.Index = NewIndex(packages)
	return snapshot
}

func (s *Service) manager(source domain.Source) (domain.Manager, error) {
	manager, ok := s.managers[source]
	if !ok {
		return nil, fmt.Errorf("gestor %q no configurado", source)
	}
	if !manager.Available() {
		return nil, fmt.Errorf("%s no está disponible", source.Label())
	}
	return manager, nil
}

func (s *Service) Detail(ctx context.Context, pkg domain.Package) (domain.Package, error) {
	manager, err := s.manager(pkg.Source)
	if err != nil {
		return domain.Package{}, err
	}
	return manager.Detail(ctx, pkg.ID)
}

func (s *Service) Supports(pkg domain.Package, op domain.Operation) bool {
	manager, ok := s.managers[pkg.Source]
	return ok && manager.Available() && manager.Supports(op)
}

func (s *Service) Label(pkg domain.Package, op domain.Operation) string {
	if manager, ok := s.managers[pkg.Source]; ok {
		return manager.OperationLabel(op)
	}
	return op.String()
}

func (s *Service) Risk(pkg domain.Package, op domain.Operation) domain.Risk {
	manager, ok := s.managers[pkg.Source]
	if !ok || !manager.Available() {
		return domain.Risk{Level: domain.RiskBlock, Reasons: []string{"el gestor no está disponible"}}
	}
	return manager.Risk(pkg, op)
}

// Command returns the exact argv that will be executed.
func (s *Service) Command(pkg domain.Package, op domain.Operation) ([]string, error) {
	manager, err := s.manager(pkg.Source)
	if err != nil {
		return nil, err
	}
	return manager.Command(op, pkg.ID)
}

// CommandLine renders the command for confirmation dialogs.
func (s *Service) CommandLine(pkg domain.Package, op domain.Operation) string {
	argv, err := s.Command(pkg, op)
	if err != nil {
		return err.Error()
	}
	return execx.Line(argv)
}

func (s *Service) Prepare(ctx context.Context, pkg domain.Package, op domain.Operation) error {
	manager, err := s.manager(pkg.Source)
	if err != nil {
		return err
	}
	if !manager.Supports(op) {
		return fmt.Errorf("%s no admite %s", pkg.Source.Label(), op)
	}
	return manager.Prepare(ctx, op, pkg.ID)
}

func (s *Service) Start(ctx context.Context, pkg domain.Package, op domain.Operation) (domain.Process, error) {
	manager, err := s.manager(pkg.Source)
	if err != nil {
		return nil, err
	}
	if !manager.Supports(op) {
		return nil, fmt.Errorf("%s no admite %s", pkg.Source.Label(), op)
	}
	return manager.Start(ctx, op, pkg.ID)
}
