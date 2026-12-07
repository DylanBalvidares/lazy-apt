package service

import (
	"context"
	"errors"
	"testing"

	"lazy-apt/internal/domain"
)

type fakeManager struct {
	source    domain.Source
	available bool
	packages  []domain.Package
	listErr   error
	details   map[string]domain.Package
	commands  map[domain.Operation][]string
}

func (f *fakeManager) Source() domain.Source { return f.source }
func (f *fakeManager) Available() bool       { return f.available }

func (f *fakeManager) ListInstalled(context.Context) ([]domain.Package, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.packages, nil
}

func (f *fakeManager) Detail(_ context.Context, id string) (domain.Package, error) {
	if pkg, ok := f.details[id]; ok {
		return pkg, nil
	}
	return domain.Package{}, errors.New("not found")
}

func (f *fakeManager) Supports(op domain.Operation) bool {
	_, ok := f.commands[op]
	return ok
}

func (f *fakeManager) OperationLabel(op domain.Operation) string { return op.String() }

func (f *fakeManager) Risk(pkg domain.Package, op domain.Operation) domain.Risk {
	return domain.Risk{Level: domain.RiskNone}
}

func (f *fakeManager) Command(op domain.Operation, id string) ([]string, error) {
	args, ok := f.commands[op]
	if !ok {
		return nil, errors.New("unsupported")
	}
	return append([]string{"tool"}, args...), nil
}

func (f *fakeManager) Prepare(context.Context, domain.Operation, string) error { return nil }

func (f *fakeManager) Start(context.Context, domain.Operation, string) (domain.Process, error) {
	return nil, errors.New("not implemented")
}

func aptPackage(name string) domain.Package {
	return domain.Package{
		ID: name, Name: name, Source: domain.SourceAPT, Status: domain.StatusInstalled,
		Details: []domain.Detail{{Key: "seccion", Label: "Sección", Value: "utils"}},
	}
}

func TestLoadKeepsWorkingManagersWhenOneFails(t *testing.T) {
	aptManager := &fakeManager{source: domain.SourceAPT, available: true, packages: []domain.Package{aptPackage("curl")}}
	snapManager := &fakeManager{source: domain.SourceSnap, available: false}
	flatpakManager := &fakeManager{source: domain.SourceFlatpak, available: true, listErr: errors.New("flatpak roto")}

	snapshot := New(aptManager, snapManager, flatpakManager).Load(context.Background())
	if len(snapshot.Packages) != 1 || snapshot.Packages[0].Name != "curl" {
		t.Fatalf("packages = %#v", snapshot.Packages)
	}
	if len(snapshot.Sources) != 3 {
		t.Fatalf("sources = %#v", snapshot.Sources)
	}
	if snapshot.Sources[1].Available {
		t.Fatal("snap should be unavailable")
	}
	if snapshot.Sources[2].Err == "" {
		t.Fatal("flatpak error should be reported")
	}
	if snapshot.Index == nil || snapshot.Index.Packages() == nil {
		t.Fatal("index was not built")
	}
}

func TestDetailAndOperationsResolveBySource(t *testing.T) {
	aptManager := &fakeManager{
		source:    domain.SourceAPT,
		available: true,
		details:   map[string]domain.Package{"curl": aptPackage("curl")},
		commands:  map[domain.Operation][]string{domain.OpRemove: {"remove", "curl"}},
	}
	snapManager := &fakeManager{source: domain.SourceSnap, available: false, commands: map[domain.Operation][]string{domain.OpRemove: {"remove", "curl"}}}
	svc := New(aptManager, snapManager)

	pkg, err := svc.Detail(context.Background(), domain.Package{ID: "curl", Source: domain.SourceAPT})
	if err != nil || pkg.Name != "curl" {
		t.Fatalf("detail = %#v, %v", pkg, err)
	}
	if !svc.Supports(domain.Package{ID: "curl", Source: domain.SourceAPT}, domain.OpRemove) {
		t.Fatal("APT remove should be supported")
	}
	if svc.Supports(domain.Package{ID: "curl", Source: domain.SourceSnap}, domain.OpRemove) {
		t.Fatal("operations on an unavailable manager must not be supported")
	}
	if risk := svc.Risk(domain.Package{ID: "curl", Source: domain.SourceSnap}, domain.OpRemove); risk.Level != domain.RiskBlock {
		t.Fatalf("unavailable manager risk = %v, want block", risk.Level)
	}
	if line := svc.CommandLine(domain.Package{ID: "curl", Source: domain.SourceAPT}, domain.OpRemove); line != "tool remove curl" {
		t.Fatalf("command line = %q", line)
	}
	if _, err := svc.Detail(context.Background(), domain.Package{ID: "curl", Source: domain.SourceSnap}); err == nil {
		t.Fatal("detail from an unavailable manager must fail")
	}
}

func TestDefaultSourcePrefersAPT(t *testing.T) {
	snap := &fakeManager{source: domain.SourceSnap, available: true}
	apt := &fakeManager{source: domain.SourceAPT, available: true}
	if got := New(snap, apt).DefaultSource(); got != domain.SourceAPT {
		t.Fatalf("default source = %q, want apt", got)
	}
	if got := New(snap).DefaultSource(); got != domain.SourceSnap {
		t.Fatalf("default source = %q, want snap", got)
	}
}
