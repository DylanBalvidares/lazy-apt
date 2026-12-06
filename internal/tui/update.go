package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/service"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureListSelectionVisible()
		m.ensureFilterCursorVisible()
		m.clampDetailScroll()
		return m, nil
	case catalogMsg:
		m.loading = false
		m.catalogFailed = msg.err != nil
		if msg.err != nil {
			m.status = "No se pudo cargar el catálogo · Ctrl+R para reintentar"
			m.statusTone = toneError
			return m, nil
		}
		selectedName := m.selectedPackage().Name
		m.all = msg.packages
		m.detailCache = make(map[string]domain.Package)
		m.visible = m.visiblePackages()
		m.selected = indexOfPackage(m.visible, selectedName)
		m.ensureListSelectionVisible()
		if len(m.all) == 0 {
			m.status = "El catálogo está vacío · pulsa r para actualizar los índices"
			m.statusTone = toneInfo
			m.detail = nil
			m.detailLoading = false
			return m, nil
		}
		m.status = "Catálogo actualizado"
		m.statusTone = toneSuccess
		if len(m.visible) > 0 {
			return m, m.selectCurrent()
		}
		m.detail = nil
		m.detailLoading = false
		return m, nil
	case detailMsg:
		if msg.err != nil {
			if msg.name == m.selectedPackage().Name {
				m.detailErr = msg.err.Error()
				m.detailLoading = false
				m.status = "No se pudo cargar el detalle · Enter para reintentar"
				m.statusTone = toneError
			}
			return m, nil
		}
		if m.detailCache == nil {
			m.detailCache = make(map[string]domain.Package)
		}
		m.detailCache[msg.pkg.Name] = msg.pkg
		if msg.pkg.Name == m.selectedPackage().Name {
			m.detail = &msg.pkg
			m.detailErr = ""
			m.detailLoading = false
		}
		return m, nil
	case preparedMsg:
		if msg.id != m.prepareID || m.modal != "checking" {
			return m, nil
		}
		if m.prepareCancel != nil {
			m.prepareCancel()
			m.prepareCancel = nil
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
	case operationDoneMsg:
		m.modal = ""
		m.confirmText = ""
		m.detail = nil
		m.detailLoading = false
		m.statusTone = toneInfo
		if msg.err != nil {
			m.status = "La operación terminó con error: " + msg.err.Error()
			m.statusTone = toneError
		} else {
			m.status = "Operación terminada; actualizando catálogo…"
			m.statusTone = toneSuccess
		}
		m.loading = true
		return m, tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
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

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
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
		m.refreshVisible()
		if len(m.visible) == 0 {
			m.detail = nil
			m.detailErr = ""
			m.detailLoading = false
			return nil
		}
		return m.selectCurrent()
	}
	if m.filtering {
		switch key {
		case "esc":
			m.filtering = false
		case "enter":
			return m.applyFilterChoice()
		case "tab":
			m.filterTab = (m.filterTab + 1) % 3
			m.filterScroll = 0
			m.setFilterCursor(m.filterTab)
		case "up", "k":
			m.moveFilterCursor(-1)
		case "down", "j":
			m.moveFilterCursor(1)
		case "c":
			m.filterDraft = m.filter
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
		m.loading = true
		m.status = "Reintentando carga del catálogo…"
		m.statusTone = toneInfo
		return tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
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
			return m.moveSelection(-max(1, m.listViewportRows()))
		}
	case "pgdown":
		if m.focus == focusDetail {
			m.scrollDetail(max(1, m.detailViewportRows()))
		} else {
			return m.moveSelection(max(1, m.listViewportRows()))
		}
	case "home":
		if m.focus == focusDetail {
			m.detailScroll = 0
		} else if len(m.visible) > 0 {
			m.selected = 0
			m.listScroll = 0
			return m.selectCurrent()
		}
	case "end":
		if m.focus == focusDetail {
			m.detailScroll = max(0, len(m.detailLines())-m.detailViewportRows())
		} else if len(m.visible) > 0 {
			m.selected = len(m.visible) - 1
			m.ensureListSelectionVisible()
			return m.selectCurrent()
		}
	case "enter":
		if m.catalogFailed {
			m.loading = true
			m.catalogFailed = false
			return tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
		}
		if m.focus == focusDetail && m.detailErr != "" {
			return m.retryDetail()
		}
	case "i":
		return m.beginOperation(domain.OpInstall)
	case "u":
		return m.beginOperation(domain.OpUpgrade)
	case "d":
		return m.beginOperation(domain.OpRemove)
	case "p":
		return m.beginOperation(domain.OpPurge)
	case "r":
		return m.beginOperation(domain.OpUpdate)
	}
	return nil
}

func (m *Model) applyClearFilters() tea.Cmd {
	m.filter = service.Filter{}
	m.filterDraft = m.filter
	m.filtering = false
	m.refreshVisible()
	m.status, m.statusTone = "Filtros limpiados", toneSuccess
	return m.selectCurrent()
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
			if m.confirmText == m.pending.Name {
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
	if len(m.visible) == 0 {
		return nil
	}
	m.selected = min(max(0, m.selected+delta), len(m.visible)-1)
	m.ensureListSelectionVisible()
	return m.selectCurrent()
}

func (m *Model) ensureListSelectionVisible() {
	rows := max(1, m.listViewportRows())
	if m.selected < m.listScroll {
		m.listScroll = m.selected
	}
	if m.selected >= m.listScroll+rows {
		m.listScroll = m.selected - rows + 1
	}
	m.listScroll = max(0, min(m.listScroll, max(0, len(m.visible)-rows)))
}

func (m *Model) selectCurrent() tea.Cmd {
	pkg := m.selectedPackage()
	if pkg.Name == "" {
		m.detail = nil
		m.detailErr = ""
		m.detailLoading = false
		return nil
	}
	if cached, ok := m.detailCache[pkg.Name]; ok {
		pkg = cached
		m.detailLoading = false
	} else {
		m.detailLoading = true
	}
	m.detail = &pkg
	m.detailErr = ""
	m.detailScroll = 0
	if _, ok := m.detailCache[pkg.Name]; ok {
		return nil
	}
	return m.loadDetail(pkg.Name)
}

func (m *Model) retryDetail() tea.Cmd {
	pkg := m.selectedPackage()
	if pkg.Name == "" {
		return nil
	}
	m.detailErr = ""
	m.detailLoading = true
	m.status = "Reintentando detalle…"
	m.statusTone = toneInfo
	return m.loadDetail(pkg.Name)
}

func (m *Model) scrollDetail(delta int) {
	m.detailScroll = max(0, min(m.detailScroll+delta, max(0, len(m.detailLines())-m.detailViewportRows())))
}

func (m *Model) clampDetailScroll() {
	m.detailScroll = max(0, min(m.detailScroll, max(0, len(m.detailLines())-m.detailViewportRows())))
}

func indexOfPackage(packages []domain.Package, name string) int {
	for i, pkg := range packages {
		if pkg.Name == name {
			return i
		}
	}
	return 0
}

func (m *Model) beginOperation(op domain.Operation) tea.Cmd {
	pkg := m.selectedPackage()
	if op != domain.OpUpdate && pkg.Name == "" {
		m.status = "Selecciona un paquete para comenzar"
		m.statusTone = toneInfo
		return nil
	}
	m.pendingOp = op
	m.modal = "checking"
	m.modalScroll = 0
	m.status = "Comprobando estado de APT…"
	m.statusTone = toneInfo
	m.prepareID++
	ctx, cancel := context.WithCancel(context.Background())
	m.prepareCancel = cancel
	return m.prepare(ctx, m.prepareID, op, pkg)
}

func (m *Model) executePending() tea.Cmd {
	cmd, err := commandFor(m.pendingOp, m.pending.Name)
	if err != nil {
		m.modal = "error"
		m.status = err.Error()
		m.statusTone = toneError
		return nil
	}
	m.modal = "running"
	if m.pendingOp == domain.OpUpdate {
		m.status = "Ejecutando apt-get update…"
	} else {
		m.status = fmt.Sprintf("Ejecutando %s %s…", m.pendingOp.String(), m.pending.Name)
	}
	m.statusTone = toneInfo
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return operationDoneMsg{err: err} })
}
