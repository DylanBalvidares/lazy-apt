package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/execx"
)

const maxLogLines = 2000

type operationState struct {
	pkg     domain.Package
	op      domain.Operation
	label   string
	command string
	phase   string

	progress   float64
	determined bool
	spinner    int

	lines  []string
	limit  int
	scroll int
	follow bool

	proc     domain.Process
	started  time.Time
	elapsed  time.Duration
	exitCode int
	err      error
	finished bool
	notice   string
}

type opStartedMsg struct {
	proc domain.Process
	err  error
}

type opEventMsg struct {
	event domain.Event
	ok    bool
}

type opTickMsg struct{}

func waitEvent(proc domain.Process) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-proc.Events()
		return opEventMsg{event: event, ok: ok}
	}
}

func (m *Model) startOperation() tea.Cmd {
	argv, err := m.service.Command(m.pending, m.pendingOp)
	if err != nil {
		m.modal = "error"
		m.status = err.Error()
		m.statusTone = toneError
		return nil
	}
	m.op = &operationState{
		pkg:     m.pending,
		op:      m.pendingOp,
		label:   m.service.Label(m.pending, m.pendingOp),
		command: execx.Line(argv),
		phase:   "Iniciando…",
		limit:   maxLogLines,
		follow:  true,
		started: time.Now(),
	}
	m.modal = ""
	m.status = "Operación en curso"
	m.statusTone = toneInfo

	svc := m.service
	pkg := m.pending
	op := m.pendingOp
	return tea.Batch(
		func() tea.Msg {
			proc, err := svc.Start(context.Background(), pkg, op)
			return opStartedMsg{proc: proc, err: err}
		},
		tea.Tick(time.Second, func(time.Time) tea.Msg { return opTickMsg{} }),
	)
}

func (m *Model) handleOperationKey(msg tea.KeyMsg) tea.Cmd {
	op := m.op
	key := msg.String()

	if key == "pgup" {
		op.scrollBy(-max(1, m.operationLogRows()), len(m.operationLogLines()))
		return nil
	}
	if key == "pgdown" {
		op.scrollBy(max(1, m.operationLogRows()), len(m.operationLogLines()))
		return nil
	}
	if key == "up" {
		op.scrollBy(-1, len(m.operationLogLines()))
		return nil
	}
	if key == "down" {
		op.scrollBy(1, len(m.operationLogLines()))
		return nil
	}

	if op.finished {
		switch key {
		case "enter", "esc", "q", "ctrl+c":
			m.op = nil
			m.status = "Operación finalizada"
			return m.selectCurrent()
		}
		return nil
	}

	if key == "ctrl+c" {
		if op.proc == nil {
			return nil
		}
		if err := op.proc.Cancel(); err != nil {
			op.notice = err.Error()
		} else {
			op.notice = "Cancelación enviada; esperando al gestor"
		}
		return nil
	}
	if op.proc != nil {
		if data := keyBytes(msg); len(data) > 0 {
			_, _ = op.proc.Write(data)
		}
	}
	return nil
}

func keyBytes(msg tea.KeyMsg) []byte {
	switch msg.Type {
	case tea.KeyRunes:
		return []byte(string(msg.Runes))
	case tea.KeyEnter:
		return []byte("\r")
	case tea.KeyBackspace:
		return []byte{0x7f}
	case tea.KeySpace:
		return []byte(" ")
	case tea.KeyTab:
		return []byte("\t")
	case tea.KeyEsc:
		return []byte{0x1b}
	case tea.KeyUp:
		return []byte("\x1b[A")
	case tea.KeyDown:
		return []byte("\x1b[B")
	case tea.KeyLeft:
		return []byte("\x1b[D")
	case tea.KeyRight:
		return []byte("\x1b[C")
	case tea.KeyCtrlD:
		return []byte{0x04}
	case tea.KeyCtrlL:
		return []byte{0x0c}
	}
	return nil
}

func (op *operationState) appendLine(line string) {
	if len(op.lines) >= op.limit {
		op.lines = append(op.lines[:0], op.lines[len(op.lines)-op.limit+1:]...)
		if op.scroll > 0 {
			op.scroll--
		}
	}
	op.lines = append(op.lines, line)
}

func (op *operationState) scrollBy(delta, total int) {
	op.follow = false
	maxScroll := max(0, total-1)
	op.scroll = max(0, min(op.scroll+delta, maxScroll))
	if op.scroll == max(0, total-1) {
		op.follow = true
	}
}

func (m Model) operationLogRows() int {
	op := m.op
	if op == nil {
		return 1
	}
	info := len(m.operationInfoLines())
	footer := len(m.operationFooterLines())
	// Content: info + blank + log header + log + blank + footer, plus the
	// panel title and borders.
	return max(1, m.height-2-info-footer-3)
}

func (m Model) operationLogLines() []string {
	if m.op == nil {
		return nil
	}
	return m.op.lines
}

func (m Model) operationInfoLines() []string {
	op := m.op
	width := max(1, m.width-4)
	const labelWidth = 9

	var lines []string
	// The command is always shown in full, wrapped instead of truncated.
	command := wrapText(op.command, max(1, width-labelWidth))
	if len(command) == 0 {
		command = []string{""}
	}
	for i, part := range command {
		label := strings.Repeat(" ", labelWidth)
		if i == 0 {
			label = fmt.Sprintf("%-*s", labelWidth, "Comando")
		}
		lines = append(lines, label+part)
	}

	phase := fmt.Sprintf("%-*s%s", labelWidth, "Fase", op.phase)
	lines = append(lines, alignLine(phase, styleMuted(clockText(op.elapsed)), width))
	lines = append(lines, op.progressBar())
	if op.notice != "" {
		lines = append(lines, "", styleWarning("⚠ "+op.notice))
	}
	return lines
}

func (m Model) operationFooterLines() []string {
	op := m.op
	if op.finished {
		if op.err != nil || op.exitCode != 0 {
			code := fmt.Sprintf("código %d", op.exitCode)
			if op.exitCode == 0 && op.err != nil {
				code = "sin código de salida"
			}
			lines := []string{styleDanger(fmt.Sprintf("✗ Falló · %s · %s", code, durationText(op.elapsed)))}
			if op.err != nil {
				lines = append(lines, styleMuted("  "+op.err.Error()))
			}
			lines = append(lines, "  Revisa la salida; el paquete puede seguir instalado.  Enter vuelve")
			return lines
		}
		return []string{
			styleSuccess(fmt.Sprintf("✓ Completado · código 0 · %s", durationText(op.elapsed))),
			styleMuted("  Enter vuelve a la lista"),
		}
	}
	return []string{
		styleMuted("Ctrl+C cancela antes de la modificación · PgUp/PgDn desplaza · el resto de teclas se envía al proceso"),
	}
}

func (op *operationState) progressBar() string {
	const width = 32
	if op.determined {
		filled := int(op.progress * float64(width))
		filled = max(0, min(width, filled))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
		return fmt.Sprintf("[%s] %d %%", bar, int(op.progress*100))
	}
	return fmt.Sprintf("[%s%s] indeterminado", []string{"◐", "◓", "◑", "◒"}[op.spinner%4], strings.Repeat("·", width-1))
}

func (m Model) operationView() string {
	op := m.op
	title := op.pkg.Source.Short() + " · " + op.label + " · " + op.pkg.Name
	info := m.operationInfoLines()
	footer := m.operationFooterLines()
	logRows := m.operationLogRows()

	logHeader := "Salida · siguiendo"
	if !op.follow {
		logHeader = "Salida · en pausa"
	}
	logLines := op.lines
	start := min(op.scroll, max(0, len(logLines)-logRows))
	if op.follow {
		start = max(0, len(logLines)-logRows)
	}
	end := min(len(logLines), start+logRows)
	visible := make([]string, 0, logRows)
	if len(logLines) == 0 {
		visible = append(visible, styleMuted("│ esperando salida del gestor…"))
	} else {
		for _, line := range logLines[start:end] {
			visible = append(visible, "│ "+line)
		}
	}
	if end < len(logLines) {
		visible[len(visible)-1] = styleMuted("↓ más log · PgDn")
	}

	lines := append([]string{}, info...)
	lines = append(lines, "", styleTitle(logHeader))
	lines = append(lines, visible...)
	lines = append(lines, "")
	lines = append(lines, footer...)
	return renderPanel(title, lines, m.width, m.height, true)
}

func clockText(duration time.Duration) string {
	seconds := int(duration.Seconds())
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func durationText(duration time.Duration) string {
	if duration < time.Minute {
		return strings.Replace(fmt.Sprintf("%.1f s", duration.Seconds()), ".", ",", 1)
	}
	return clockText(duration)
}
