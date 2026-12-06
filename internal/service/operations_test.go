package service

import (
	"context"
	"errors"
	"testing"

	"lazy-apt/internal/domain"
)

type operationAdapterStub struct {
	busy      bool
	busyErr   error
	argsErr   error
	busyCalls int
	argsCalls int
}

func (a *operationAdapterStub) Arguments(domain.Operation, string) ([]string, error) {
	a.argsCalls++
	return nil, a.argsErr
}

func (a *operationAdapterStub) Busy(context.Context) (bool, error) {
	a.busyCalls++
	return a.busy, a.busyErr
}

func TestPrepareChecksBusyAndArgumentsWithoutSimulation(t *testing.T) {
	t.Run("valid operation", func(t *testing.T) {
		adapter := &operationAdapterStub{}
		if err := NewOperations(adapter).Prepare(context.Background(), domain.OpInstall, "demo"); err != nil {
			t.Fatalf("Prepare returned error: %v", err)
		}
		if adapter.busyCalls != 1 || adapter.argsCalls != 1 {
			t.Fatalf("calls: Busy=%d Arguments=%d, want 1 each", adapter.busyCalls, adapter.argsCalls)
		}
	})

	t.Run("busy operation", func(t *testing.T) {
		adapter := &operationAdapterStub{busy: true}
		if err := NewOperations(adapter).Prepare(context.Background(), domain.OpRemove, "demo"); err == nil {
			t.Fatal("Prepare succeeded while APT was busy")
		}
		if adapter.argsCalls != 0 {
			t.Fatalf("Arguments called %d times while busy, want 0", adapter.argsCalls)
		}
	})

	t.Run("refresh without package", func(t *testing.T) {
		adapter := &operationAdapterStub{}
		if err := NewOperations(adapter).Prepare(context.Background(), domain.OpUpdate, ""); err != nil {
			t.Fatalf("Prepare rejected index refresh: %v", err)
		}
		if adapter.argsCalls != 1 {
			t.Fatalf("Arguments called %d times, want 1", adapter.argsCalls)
		}
	})

	t.Run("missing package", func(t *testing.T) {
		adapter := &operationAdapterStub{}
		if err := NewOperations(adapter).Prepare(context.Background(), domain.OpInstall, ""); err == nil {
			t.Fatal("Prepare accepted an empty package name")
		}
		if adapter.busyCalls != 0 || adapter.argsCalls != 0 {
			t.Fatalf("called adapter for missing package: Busy=%d Arguments=%d", adapter.busyCalls, adapter.argsCalls)
		}
	})

	t.Run("busy check error", func(t *testing.T) {
		wantErr := errors.New("fuser failed")
		adapter := &operationAdapterStub{busyErr: wantErr}
		if err := NewOperations(adapter).Prepare(context.Background(), domain.OpInstall, "demo"); !errors.Is(err, wantErr) {
			t.Fatalf("Prepare error = %v, want %v", err, wantErr)
		}
	})
}
