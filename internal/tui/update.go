package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/domain"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureListSelectionVisible()
		m.ensureFilterCursorVisible()
		m.clampDetailScroll()
		if m.op != nil && m.op.proc != nil {
			_ = m.op.proc.Resize(m.width, m.height)
		}
		return m, nil
	case catalogMsg:
		m.loading = false
		m.snapshot = msg.snapshot
		m.catalogFailed = !m.anySourceAvailable()
		m.detailCache = make(map[string]domain.Package)
		m.detail = nil
		m.detailErr = ""
		m.detailLoading = false
		m.refreshMatches()
		if m.catalogFailed {
			m.status = "Ningún gestor disponible · Ctrl+R para reintentar"
			m.statusTone = toneError
			return m, nil
		}
		if warnings := m.unavailableSources(); len(warnings) > 0 {
			m.status = "Catálogo cargado con avisos: " + joinWarnings(warnings)
			m.statusTone = toneInfo
		} else {
			m.status = "Catálogo actualizado"
			m.statusTone = toneSuccess
		}
		if len(m.matches) == 0 {
			m.status = "No hay paquetes instalados que coincidan"
			m.statusTone = toneInfo
			return m, nil
		}
		return m, m.selectCurrent()
	case detailMsg:
		if msg.err != nil {
			if msg.key == m.selectedPackage().Key() {
				m.detailErr = msg.err.Error()
				m.detailLoading = false
				m.status = "No se pudo cargar el detalle · Enter para reintentar"
				m.statusTone = toneError
			}
			return m, nil
		}
		m.detailCache[msg.key] = msg.pkg
		if msg.key == m.selectedPackage().Key() {
			m.detail = &msg.pkg
			m.detailErr = ""
			m.detailLoading = false
		}
		return m, nil
	case preparedMsg:
		if m.prepareCancel != nil {
			m.prepareCancel()
			m.prepareCancel = nil
		}
		if msg.id != m.prepareID || m.modal != "checking" {
			return m, nil
		}
		if msg.err != nil {
			m.modal = "error"
			m.status = msg.err.Error()
			m.statusTone = toneError
			m.modalScroll = 0
			return m, nil
		}
		m.pending = msg.pkg
		m.risk = msg.risk
		m.confirmText = ""
		m.confirmBad = false
		m.modalScroll = 0
		switch m.risk.Level {
		case domain.RiskBlock:
			m.modal = "blocked"
		case domain.RiskWarn:
			m.modal = "confirmName"
		default:
			m.modal = "confirm"
		}
		return m, nil
	case opStartedMsg:
		if m.op == nil {
			return m, nil
		}
		if msg.err != nil {
			m.op.err = msg.err
			m.op.finished = true
			m.op.elapsed = time.Since(m.op.started)
			m.status = "No se pudo iniciar la operación: " + msg.err.Error()
			m.statusTone = toneError
			return m, nil
		}
		m.op.proc = msg.proc
		_ = msg.proc.Resize(m.width, m.height)
		return m, waitEvent(msg.proc)
	case opEventMsg:
		return m.handleOperationEvent(msg)
	case opTickMsg:
		if m.op == nil || m.op.finished {
			return m, nil
		}
		m.op.elapsed = time.Since(m.op.started)
		m.op.spinner++
		return m, tea.Tick(time.Second, func(time.Time) tea.Msg { return opTickMsg{} })
	case spinnerMsg:
		if m.loading || m.detailLoading {
			m.spinner = (m.spinner + 1) % 4
			return m, tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} })
		}
		return m, nil
	case tea.KeyMsg:
		return m, m.handleKey(msg)
	}
	return m, nil
}

func (m Model) anySourceAvailable() bool {
	for _, state := range m.snapshot.Sources {
		if state.Available {
			return true
		}
	}
	return false
}

func joinWarnings(warnings []string) string {
	result := ""
	for i, warning := range warnings {
		if i > 0 {
			result += " · "
		}
		result += warning
	}
	return result
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if m.op != nil {
		return m.handleOperationKey(msg)
	}
	if m.searching {
		switch key {
		case "esc", "enter":
			m.searching = false
		case "ctrl+u":
			m.query = ""
		case "backspace":
			queryRunes := []rune(m.query)
			if len(queryRunes) > 0 {
				m.query = string(queryRunes[:len(queryRunes)-1])
			}
		default:
			if msg.Type == tea.KeyRunes {
				m.query += string(msg.Runes)
			}
		}
		m.refreshMatches()
		m.selected = 0
		m.listScroll = 0
		if len(m.matches) == 0 {
			m.detail = nil
			m.detailErr = ""
			m.detailLoading = false
			return nil
		}
		return m.selectCurrent()
	}
	if m.filtering {
		tabs := m.filterTabsList()
		switch key {
		case "esc":
			m.filtering = false
			m.filterCounts = nil
		case "enter":
			return m.applyFilterChoice()
		case "tab":
			if len(tabs) > 0 {
				m.filterTab = (m.filterTab + 1) % len(tabs)
				m.filterScroll = 0
			}
		case "up", "k":
			m.moveFilterCursor(-1)
		case "down", "j":
			m.moveFilterCursor(1)
		case "c":
			return m.applyClearFilters()
		case "pgup":
			m.moveFilterCursor(-m.filterViewportRows())
		case "pgdown":
			m.moveFilterCursor(m.filterViewportRows())
		}
		return nil
	}
	if m.modal != "" {
		return m.handleModalKey(key, msg)
	}
	switch key {
	case "ctrl+c", "q":
		return tea.Quit
	case "ctrl+r":
		return m.reloadCatalog()
	case "?", "h":
		m.modal, m.modalScroll = "help", 0
	case "tab":
		if m.focus == focusList {
			m.focus = focusDetail
		} else {
			m.focus = focusList
		}
	case "/":
		m.focus = focusList
		m.searching = true
	case "f":
		m.beginFilters()
	case "up", "k":
		if m.focus == focusDetail {
			m.scrollDetail(-1)
		} else {
			return m.moveSelection(-1)
		}
	case "down", "j":
		if m.focus == focusDetail {
			m.scrollDetail(1)
		} else {
			return m.moveSelection(1)
		}
	case "pgup":
		if m.focus == focusDetail {
			m.scrollDetail(-max(1, m.detailViewportRows()))
		} else {
			return m.moveSelection(-max(1, m.pageSize))
		}
	case "pgdown":
		if m.focus == focusDetail {
			m.scrollDetail(max(1, m.detailViewportRows()))
		} else {
			return m.moveSelection(max(1, m.pageSize))
		}
	case "home":
		if m.focus == focusDetail {
			m.detailScroll = 0
		} else if len(m.matches) > 0 {
			m.selected = 0
			m.listScroll = 0
			return m.selectCurrent()
		}
	case "end":
		if m.focus == focusDetail {
			m.detailScroll = max(0, len(m.detailLines())-m.detailViewportRows())
		} else if len(m.matches) > 0 {
			m.selected = len(m.matches) - 1
			m.ensureListSelectionVisible()
			return m.selectCurrent()
		}
	case "enter":
		if m.catalogFailed {
			return m.reloadCatalog()
		}
		if m.focus == focusDetail && m.detailErr != "" {
			return m.retryDetail()
		}
	case "u":
		return m.beginOperation(domain.OpUpgrade)
	case "d":
		return m.beginOperation(domain.OpRemove)
	case "p":
		return m.beginOperation(domain.OpPurge)
	case "r":
		return m.beginOperation(domain.OpRefresh)
	}
	return nil
}

func (m *Model) reloadCatalog() tea.Cmd {
	m.loading = true
	m.catalogFailed = false
	m.status = "Reintentando carga del catálogo…"
	m.statusTone = toneInfo
	return tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
}

func (m *Model) handleModalKey(key string, msg tea.KeyMsg) tea.Cmd {
	if key == "ctrl+c" {
		if m.prepareCancel != nil {
			m.prepareCancel()
			m.prepareCancel = nil
		}
		m.modal = ""
		return nil
	}
	if key == "pgup" {
		m.modalScroll = max(0, m.modalScroll-max(1, m.modalViewportRows()))
		return nil
	}
	if key == "pgdown" {
		m.modalScroll = min(max(0, len(m.modalLines())-m.modalViewportRows()), m.modalScroll+max(1, m.modalViewportRows()))
		return nil
	}
	if key == "up" {
		m.modalScroll = max(0, m.modalScroll-1)
		return nil
	}
	if key == "down" {
		m.modalScroll = min(max(0, len(m.modalLines())-m.modalViewportRows()), m.modalScroll+1)
		return nil
	}
	switch m.modal {
	case "checking":
		if key == "esc" || key == "q" {
			if m.prepareCancel != nil {
				m.prepareCancel()
				m.prepareCancel = nil
			}
			m.modal = ""
			m.status, m.statusTone = "Comprobación cancelada", toneInfo
		}
	case "help", "error", "blocked":
		if key == "esc" || key == "enter" || key == "q" {
			m.modal = ""
		}
	case "confirm":
		if key == "esc" {
			m.modal = ""
		} else if key == "enter" {
			return m.executePending()
		}
	case "confirmName":
		switch key {
		case "esc":
			m.modal = ""
			m.confirmText = ""
			m.confirmBad = false
		case "enter":
			if m.confirmText == m.pending.Name || m.confirmText == m.pending.ID {
				return m.executePending()
			}
			m.confirmBad = true
		case "backspace":
			confirmRunes := []rune(m.confirmText)
			if len(confirmRunes) > 0 {
				m.confirmText = string(confirmRunes[:len(confirmRunes)-1])
			}
			m.confirmBad = false
		default:
			if msg.Type == tea.KeyRunes {
				m.confirmText += string(msg.Runes)
				m.confirmBad = false
			}
		}
	}
	return nil
}

func (m *Model) moveSelection(delta int) tea.Cmd {
	if len(m.matches) == 0 {
		return nil
	}
	m.selected = min(max(0, m.selected+delta), len(m.matches)-1)
	m.ensureListSelectionVisible()
	return m.selectCurrent()
}

func (m *Model) selectCurrent() tea.Cmd {
	pkg := m.selectedPackage()
	if pkg.Key() == "" {
		m.detail = nil
		m.detailErr = ""
		m.detailLoading = false
		return nil
	}
	if cached, ok := m.detailCache[pkg.Key()]; ok {
		pkg = cached
		m.detailLoading = false
	} else {
		m.detailLoading = true
	}
	m.detail = &pkg
	m.detailErr = ""
	m.detailScroll = 0
	if _, ok := m.detailCache[pkg.Key()]; ok {
		return nil
	}
	return m.loadDetail(pkg)
}

func (m *Model) retryDetail() tea.Cmd {
	pkg := m.selectedPackage()
	if pkg.Key() == "" {
		return nil
	}
	m.detailErr = ""
	m.detailLoading = true
	m.status = "Reintentando detalle…"
	m.statusTone = toneInfo
	return m.loadDetail(pkg)
}

func (m *Model) scrollDetail(delta int) {
	m.detailScroll = max(0, min(m.detailScroll+delta, max(0, len(m.detailLines())-m.detailViewportRows())))
}

func (m *Model) clampDetailScroll() {
	m.detailScroll = max(0, min(m.detailScroll, max(0, len(m.detailLines())-m.detailViewportRows())))
}

func (m *Model) beginOperation(op domain.Operation) tea.Cmd {
	pkg := m.selectedPackage()
	if op == domain.OpRefresh {
		source := pkg.Source
		if source == "" {
			source = m.service.DefaultSource()
		}
		pkg = domain.Package{Source: source, Name: "índices", Details: []domain.Detail{}}
	} else if pkg.Key() == "" {
		m.status = "Selecciona un paquete para comenzar"
		m.statusTone = toneInfo
		return nil
	}
	if pkg.Source == "" {
		m.status = "No hay ningún gestor disponible"
		m.statusTone = toneError
		return nil
	}
	if !m.service.Supports(pkg, op) {
		m.status = fmt.Sprintf("%s no admite %s todavía", pkg.Source.Label(), m.service.Label(pkg, op))
		m.statusTone = toneInfo
		return nil
	}
	m.pending = pkg
	m.pendingOp = op
	m.modal = "checking"
	m.modalScroll = 0
	m.status = "Comprobando estado…"
	m.statusTone = toneInfo
	m.prepareID++
	ctx, cancel := context.WithCancel(context.Background())
	m.prepareCancel = cancel
	return m.prepare(ctx, m.prepareID, op, pkg)
}

func (m *Model) executePending() tea.Cmd {
	return m.startOperation()
}

func (m *Model) handleOperationEvent(msg opEventMsg) (tea.Model, tea.Cmd) {
	op := m.op
	if op == nil {
		return m, nil
	}
	if !msg.ok {
		op.finished = true
		return m, nil
	}
	event := msg.event
	switch event.Kind {
	case domain.EventLine:
		op.appendLine(event.Text)
	case domain.EventPhase:
		op.phase = event.Text
	case domain.EventProgress:
		if event.Determined {
			op.progress = event.Progress
			op.determined = true
		}
	case domain.EventFinished:
		op.finished = true
		op.exitCode = event.ExitCode
		op.err = event.Err
		op.elapsed = time.Since(op.started)
		if op.proc != nil {
			_ = op.proc.Close()
		}
		m.status = "Operación terminada; actualizando catálogo…"
		m.statusTone = toneSuccess
		if event.Err != nil || event.ExitCode != 0 {
			m.statusTone = toneError
		}
		m.loading = true
		return m, tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
	}
	if op.proc != nil {
		return m, waitEvent(op.proc)
	}
	return m, nil
}
