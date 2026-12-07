package domain

import "context"

// Manager is implemented by every supported package manager.
type Manager interface {
	Source() Source
	Available() bool
	ListInstalled(context.Context) ([]Package, error)
	Detail(context.Context, string) (Package, error)
	Supports(Operation) bool
	OperationLabel(Operation) string
	Risk(Package, Operation) Risk
	// Command returns the exact argv that Start would run, including any
	// privilege elevation. It is safe to show before executing.
	Command(Operation, string) ([]string, error)
	Prepare(context.Context, Operation, string) error
	Start(context.Context, Operation, string) (Process, error)
}

type EventKind int

const (
	EventLine EventKind = iota
	EventPhase
	EventProgress
	EventFinished
)

// Event is the manager-agnostic output of an operation.
type Event struct {
	Kind       EventKind
	Text       string
	Progress   float64 // 0..1 when Determined
	Determined bool
	// Modifying marks that the manager has begun changing installed packages,
	// which disables cancellation.
	Modifying bool
	ExitCode  int
	Err       error
}

// Translator converts one line of manager output into common events.
type Translator interface {
	Translate(line string) []Event
}

// Process is a running operation with a pseudo-terminal.
type Process interface {
	Events() <-chan Event
	Write(p []byte) (int, error)
	Resize(width, height int) error
	// Cancel interrupts the process only before it starts modifying packages.
	Cancel() error
	Close() error
}
