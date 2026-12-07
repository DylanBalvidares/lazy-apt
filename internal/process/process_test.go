package process

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"lazy-apt/internal/domain"
)

func TestSanitizeRemovesControlSequences(t *testing.T) {
	raw := "\x1b[31mrojo\x1b[0m \x1b]0;título\x07texto\x01"
	got := Sanitize(raw)
	if got != "rojo texto" {
		t.Fatalf("Sanitize = %q", got)
	}
}

func TestProcessStreamsOutputAndExitCode(t *testing.T) {
	cmd := exec.Command("sh", "-c", "printf 'line one\\nline two\\n'; exit 3")
	proc, err := Start(cmd, nil)
	if err != nil {
		t.Skipf("PTY no disponible en este entorno: %v", err)
	}
	defer proc.Close()

	var lines []string
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event, ok := <-proc.Events():
			if !ok {
				t.Fatal("event channel closed without finished event")
			}
			switch event.Kind {
			case domain.EventLine:
				lines = append(lines, event.Text)
			case domain.EventFinished:
				if event.ExitCode != 3 {
					t.Fatalf("exit code = %d, want 3", event.ExitCode)
				}
				joined := strings.Join(lines, "\n")
				if !strings.Contains(joined, "line one") || !strings.Contains(joined, "line two") {
					t.Fatalf("output = %q", joined)
				}
				return
			}
		case <-deadline:
			t.Fatal("timeout waiting for process output")
		}
	}
}

func TestCancelIsBlockedAfterModificationStarts(t *testing.T) {
	proc := &Process{modifying: true}
	if err := proc.Cancel(); err == nil {
		t.Fatal("Cancel should fail once packages are being modified")
	}
}
