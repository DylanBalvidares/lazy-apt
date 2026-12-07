package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/domain"
)

func asModel(t *testing.T, model tea.Model) Model {
	t.Helper()
	switch value := model.(type) {
	case Model:
		return value
	case *Model:
		return *value
	default:
		t.Fatalf("unexpected model type %T", model)
		return Model{}
	}
}

type fakeProcess struct {
	events      chan domain.Event
	written     []byte
	cancelErr   error
	cancelCalls int
	closed      bool
	resizes     int
}

func (f *fakeProcess) Events() <-chan domain.Event { return f.events }

func (f *fakeProcess) Write(data []byte) (int, error) {
	f.written = append(f.written, data...)
	return len(data), nil
}

func (f *fakeProcess) Resize(int, int) error {
	f.resizes++
	return nil
}

func (f *fakeProcess) Cancel() error {
	f.cancelCalls++
	return f.cancelErr
}

func (f *fakeProcess) Close() error {
	f.closed = true
	return nil
}

func startedOperation(t *testing.T) (Model, *fakeProcess) {
	t.Helper()
	m := fixtureModel(100, 40)
	m.modal = "confirm"
	m.pending = m.selectedPackage()
	m.pendingOp = domain.OpPurge
	m.executePending()
	if m.op == nil {
		t.Fatal("operation window did not open")
	}
	proc := &fakeProcess{events: make(chan domain.Event, 8)}
	updated, _ := m.Update(opStartedMsg{proc: proc})
	return asModel(t, updated), proc
}

func TestOperationLifecycle(t *testing.T) {
	m, proc := startedOperation(t)
	if m.op.command == "" || !strings.Contains(m.op.command, "tool purge") {
		t.Fatalf("command = %q", m.op.command)
	}

	updated, _ := m.Update(opEventMsg{event: domain.Event{Kind: domain.EventLine, Text: "Purging curl"}, ok: true})
	m = asModel(t, updated)
	updated, _ = m.Update(opEventMsg{event: domain.Event{Kind: domain.EventPhase, Text: "Purgando paquetes", Modifying: true}, ok: true})
	m = asModel(t, updated)
	updated, _ = m.Update(opEventMsg{event: domain.Event{Kind: domain.EventProgress, Progress: 0.5, Determined: true}, ok: true})
	m = asModel(t, updated)
	if m.op.phase != "Purgando paquetes" || !m.op.determined || m.op.progress != 0.5 {
		t.Fatalf("operation state = %#v", m.op)
	}
	if len(m.op.lines) != 1 || m.op.lines[0] != "Purging curl" {
		t.Fatalf("log = %#v", m.op.lines)
	}

	updated, _ = m.Update(opEventMsg{event: domain.Event{Kind: domain.EventFinished, ExitCode: 0}, ok: true})
	m = asModel(t, updated)
	if !m.op.finished || !proc.closed {
		t.Fatalf("finished = %v closed = %v", m.op.finished, proc.closed)
	}
	if !strings.Contains(strings.Join(m.operationFooterLines(), "\n"), "Completado · código 0") {
		t.Fatalf("footer = %#v", m.operationFooterLines())
	}
	view := m.operationView()
	for _, want := range []string{"Comando", m.op.command, "Salida · siguiendo", "Completado"} {
		if !strings.Contains(view, want) {
			t.Fatalf("operation view missing %q:\n%s", want, view)
		}
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if asModel(t, updated).op != nil {
		t.Fatal("Enter did not return to the list")
	}
}

func TestOperationFailureShowsExitCode(t *testing.T) {
	m, _ := startedOperation(t)
	updated, _ := m.Update(opEventMsg{event: domain.Event{Kind: domain.EventFinished, ExitCode: 100, Err: errors.New("falló")}, ok: true})
	m = asModel(t, updated)
	footer := strings.Join(m.operationFooterLines(), "\n")
	if !strings.Contains(footer, "código 100") || !strings.Contains(footer, "falló") || !strings.Contains(footer, "Falló") {
		t.Fatalf("footer = %q", footer)
	}
	if !strings.Contains(footer, "Revisa la salida") {
		t.Fatalf("failure banner missing next step: %q", footer)
	}
}

func TestOperationCancelBeforeModification(t *testing.T) {
	m, proc := startedOperation(t)
	if cmd := m.handleOperationKey(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd != nil {
		t.Fatal("cancel should not return a command")
	}
	if proc.cancelCalls != 1 || m.op.notice == "" {
		t.Fatalf("cancel calls = %d notice = %q", proc.cancelCalls, m.op.notice)
	}

	proc.cancelErr = errors.New("la operación ya ha comenzado a modificar paquetes")
	m.handleOperationKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !strings.Contains(m.op.notice, "modificar paquetes") {
		t.Fatalf("notice = %q", m.op.notice)
	}
}

func TestOperationForwardsKeysToProcess(t *testing.T) {
	m, proc := startedOperation(t)
	m.handleOperationKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	m.handleOperationKey(tea.KeyMsg{Type: tea.KeyEnter})
	if string(proc.written) != "y\r" {
		t.Fatalf("written = %q", proc.written)
	}
	m.op.finished = true
	m.handleOperationKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	if string(proc.written) != "y\r" {
		t.Fatalf("finished operation forwarded keys: %q", proc.written)
	}
}

func TestOperationLogIsLimited(t *testing.T) {
	m, _ := startedOperation(t)
	m.op.limit = 3
	for i := 0; i < 5; i++ {
		m.op.appendLine(fmt.Sprintf("line %d", i))
	}
	if len(m.op.lines) != 3 || m.op.lines[2] != "line 4" {
		t.Fatalf("log = %#v", m.op.lines)
	}
}

func TestOperationViewFitsTerminals(t *testing.T) {
	for _, size := range []struct{ width, height int }{{40, 15}, {80, 24}, {120, 40}} {
		for _, finished := range []bool{false, true} {
			m, _ := startedOperation(t)
			m.width, m.height = size.width, size.height
			for i := 0; i < 40; i++ {
				m.op.appendLine(strings.Repeat("salida del gestor ", 4))
			}
			m.op.phase = "Purgando paquetes"
			m.op.started = time.Now()
			m.op.finished = finished
			if finished {
				m.op.exitCode = 1
				m.op.err = errors.New("error de prueba")
			}
			assertFitsTerminal(t, m.View(), size.width, size.height)
		}
	}
}
