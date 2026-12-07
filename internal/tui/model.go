package tui

import (
	"context"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/service"
)

type panelFocus int

const (
	focusList panelFocus = iota
	focusDetail
)

type statusTone int

const (
	toneInfo statusTone = iota
	toneSuccess
	toneError
)

type filterValue struct {
	value    string
	label    string
	disabled bool
	reason   string
}

type filterTab struct {
	key    string
	label  string
	values []filterValue
}

// defaultPageSize is the fixed page size; it is a field so tests can shrink it.
const defaultPageSize = 25

type Model struct {
	service    *service.Service
	snapshot   service.Snapshot
	matches    []domain.Package
	selected   int
	pageSize   int
	listScroll int
	query      string
	searching  bool

	filter       service.Filter
	filterDraft  service.Filter
	filtering    bool
	filterTab    int
	filterCursor []int
	filterScroll int
	filterCounts map[string]map[string]int

	focus  panelFocus
	width  int
	height int

	loading bool
	spinner int

	detail        *domain.Package
	detailCache   map[string]domain.Package
	detailErr     string
	detailLoading bool
	detailScroll  int

	modal       string
	modalScroll int
	status      string
	statusTone  statusTone
	op          *operationState

	pending       domain.Package
	pendingOp     domain.Operation
	risk          domain.Risk
	confirmText   string
	confirmBad    bool
	catalogFailed bool
	prepareID     uint64
	prepareCancel context.CancelFunc
}

type catalogMsg struct {
	snapshot service.Snapshot
}

type detailMsg struct {
	key string
	pkg domain.Package
	err error
}

type preparedMsg struct {
	id   uint64
	pkg  domain.Package
	risk domain.Risk
	err  error
}

type spinnerMsg struct{}

func NewModel(packages *service.Service) Model {
	return Model{
		service:     packages,
		pageSize:    defaultPageSize,
		loading:     true,
		detailCache: make(map[string]domain.Package),
		status:      "Cargando paquetes instalados…",
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
}

func (m Model) loadCatalog() tea.Cmd {
	return func() tea.Msg {
		return catalogMsg{snapshot: m.service.Load(context.Background())}
	}
}

func (m Model) loadDetail(pkg domain.Package) tea.Cmd {
	return func() tea.Msg {
		detail, err := m.service.Detail(context.Background(), pkg)
		return detailMsg{key: pkg.Key(), pkg: detail, err: err}
	}
}

func (m Model) prepare(ctx context.Context, id uint64, op domain.Operation, pkg domain.Package) tea.Cmd {
	return func() tea.Msg {
		if op != domain.OpRefresh {
			detail, err := m.service.Detail(ctx, pkg)
			if err != nil {
				return preparedMsg{id: id, err: err}
			}
			pkg = detail
		}
		if err := m.service.Prepare(ctx, pkg, op); err != nil {
			return preparedMsg{id: id, pkg: pkg, err: err}
		}
		return preparedMsg{id: id, pkg: pkg, risk: m.service.Risk(pkg, op)}
	}
}

// currentPage slices the cached matches. The page is derived from the selected
// index, so search and filters reset it by resetting the selection.
func (m Model) currentPage() service.Page {
	page := 1
	if m.pageSize > 0 && m.selected >= 0 {
		page = m.selected/m.pageSize + 1
	}
	return service.Paginate(m.matches, page, m.pageSize)
}

// listItems are the packages rendered by the list for the current page.
func (m Model) listItems() []domain.Package { return m.currentPage().Items }

func (m Model) selectedPackage() domain.Package {
	if m.selected < 0 || m.selected >= len(m.matches) {
		return domain.Package{}
	}
	return m.matches[m.selected]
}

func (m Model) packageCounts() (total, installed, upgradable int) {
	if m.snapshot.Index == nil {
		return 0, 0, 0
	}
	return m.snapshot.Index.Totals()
}

func (m Model) sourceState(source domain.Source) (service.SourceState, bool) {
	for _, state := range m.snapshot.Sources {
		if state.Source == source {
			return state, true
		}
	}
	return service.SourceState{}, false
}

func (m Model) unavailableSources() []string {
	var names []string
	for _, state := range m.snapshot.Sources {
		if !state.Available {
			names = append(names, state.Source.Label()+" no disponible")
			continue
		}
		if state.Err != "" {
			names = append(names, state.Source.Label()+" con avisos")
		}
	}
	return names
}

func (m *Model) refreshMatches() {
	oldKey := m.selectedPackage().Key()
	m.matches = nil
	if m.snapshot.Index != nil {
		m.matches = m.snapshot.Index.Filter(m.filter, m.query)
	}
	m.selected = 0
	if oldKey != "" {
		for i, pkg := range m.matches {
			if pkg.Key() == oldKey {
				m.selected = i
				break
			}
		}
	}
	m.listScroll = 0
	m.ensureListSelectionVisible()
	m.refreshCounts()
}

func (m *Model) refreshCounts() {
	m.filterCounts = nil
	if !m.filtering || m.snapshot.Index == nil {
		return
	}
	m.filterCounts = m.snapshot.Index.Counts(m.filterDraft, m.query)
}

func (m *Model) ensureListSelectionVisible() {
	rows := max(1, m.listViewportRows())
	page := m.currentPage()
	offset := m.selected - (page.Page-1)*page.PageSize
	if offset < 0 {
		offset = 0
	}
	if offset < m.listScroll {
		m.listScroll = offset
	}
	if offset >= m.listScroll+rows {
		m.listScroll = offset - rows + 1
	}
	m.listScroll = max(0, min(m.listScroll, max(0, len(page.Items)-rows)))
}

func (m Model) filterTabsList() []filterTab {
	tabs := []filterTab{
		{key: "source", label: "Gestor", values: m.sourceChoices()},
		{key: "status", label: "Estado", values: []filterValue{
			{value: "", label: "Todos"},
			{value: "instalado", label: "Instalado"},
			{value: "actualizable", label: "Actualizable"},
		}},
	}
	if m.snapshot.Index == nil {
		return tabs
	}
	for _, tab := range m.snapshot.Index.Tabs() {
		values := []filterValue{{value: "", label: "Todos"}}
		for _, value := range tab.Values {
			values = append(values, filterValue{value: value, label: value})
		}
		tabs = append(tabs, filterTab{key: tab.Key, label: tab.Label, values: values})
	}
	return tabs
}

func (m Model) sourceChoices() []filterValue {
	choices := []filterValue{{value: "", label: "Todos"}}
	for _, source := range m.service.Sources() {
		state, ok := m.sourceState(source)
		choice := filterValue{value: string(source), label: source.Label()}
		switch {
		case !ok || !state.Available:
			choice.disabled = true
			choice.reason = "no disponible en el sistema"
		case state.Err != "":
			choice.reason = "error al cargar: " + state.Err
		}
		choices = append(choices, choice)
	}
	return choices
}

func (m Model) currentFilterTab() filterTab {
	tabs := m.filterTabsList()
	if len(tabs) == 0 {
		return filterTab{}
	}
	index := min(max(m.filterTab, 0), len(tabs)-1)
	return tabs[index]
}

func (m *Model) tabValue(tab filterTab) string {
	switch tab.key {
	case "source":
		return string(m.filterDraft.Source)
	case "status":
		return m.filterDraft.Status
	default:
		return m.filterDraft.Meta[tab.key]
	}
}

func (m *Model) setTabValue(tab filterTab, value string) {
	switch tab.key {
	case "source":
		m.filterDraft.Source = domain.Source(value)
	case "status":
		m.filterDraft.Status = value
	default:
		if m.filterDraft.Meta == nil {
			m.filterDraft.Meta = map[string]string{}
		}
		if value == "" {
			delete(m.filterDraft.Meta, tab.key)
		} else {
			m.filterDraft.Meta[tab.key] = value
		}
	}
}

func (m *Model) setFilterCursor(tab filterTab) {
	value := m.tabValue(tab)
	for i, choice := range tab.values {
		if choice.value == value && !choice.disabled {
			m.setCursorIndex(i)
			return
		}
	}
	m.setCursorIndex(0)
}

func (m *Model) setCursorIndex(index int) {
	tabs := len(m.filterTabsList())
	if len(m.filterCursor) != tabs {
		cursor := make([]int, tabs)
		copy(cursor, m.filterCursor)
		m.filterCursor = cursor
	}
	if len(m.filterCursor) == 0 {
		return
	}
	m.filterTab = min(max(m.filterTab, 0), tabs-1)
	m.filterCursor[m.filterTab] = max(0, index)
	m.ensureFilterCursorVisible()
}

func (m *Model) ensureFilterCursorVisible() {
	if len(m.filterCursor) == 0 {
		return
	}
	visible := m.filterViewportRows()
	cursor := m.filterCursor[m.filterTab]
	if cursor < m.filterScroll {
		m.filterScroll = cursor
	}
	if cursor >= m.filterScroll+visible {
		m.filterScroll = cursor - visible + 1
	}
}

func (m *Model) beginFilters() {
	m.filterDraft = m.filter.Clone()
	m.filterTab = 0
	m.filtering = true
	m.filterScroll = 0
	m.filterCursor = make([]int, len(m.filterTabsList()))
	for index, tab := range m.filterTabsList() {
		m.filterTab = index
		m.setFilterCursor(tab)
	}
	m.filterTab = 0
	m.refreshCounts()
}

func (m *Model) moveFilterCursor(delta int) {
	tab := m.currentFilterTab()
	if len(m.filterCursor) <= m.filterTab {
		return
	}
	index := m.filterCursor[m.filterTab]
	for {
		index += delta
		if index < 0 || index >= len(tab.values) {
			return
		}
		if !tab.values[index].disabled {
			break
		}
	}
	m.filterCursor[m.filterTab] = index
	m.ensureFilterCursorVisible()
}

func (m *Model) selectedFilterChoice() (filterValue, bool) {
	tab := m.currentFilterTab()
	if len(m.filterCursor) <= m.filterTab {
		return filterValue{}, false
	}
	index := m.filterCursor[m.filterTab]
	if index < 0 || index >= len(tab.values) {
		return filterValue{}, false
	}
	return tab.values[index], true
}

func (m *Model) applyFilterChoice() tea.Cmd {
	if choice, ok := m.selectedFilterChoice(); ok {
		m.setTabValue(m.currentFilterTab(), choice.value)
	}
	m.filter = m.filterDraft.Clone()
	m.filtering = false
	m.filterScroll = 0
	m.refreshMatches()
	m.selected = 0
	m.listScroll = 0
	m.status, m.statusTone = "Filtros aplicados", toneSuccess
	return m.selectCurrent()
}

func (m *Model) applyClearFilters() tea.Cmd {
	m.filterDraft = service.Filter{}
	m.filter = service.Filter{}
	m.filtering = false
	m.refreshMatches()
	m.selected = 0
	m.listScroll = 0
	m.status, m.statusTone = "Filtros limpiados", toneSuccess
	return m.selectCurrent()
}

func (m *Model) choiceCount(tab filterTab, choice filterValue) int {
	if choice.disabled {
		return 0
	}
	if m.filterCounts == nil {
		return 0
	}
	return m.filterCounts[tab.key][choice.value]
}

func trimText(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(value)
}

func wrapText(value string, width int) []string {
	if width < 1 {
		return []string{""}
	}
	var result []string
	for _, paragraph := range strings.Split(value, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			result = append(result, "")
			continue
		}
		line := ""
		for _, word := range words {
			for lipgloss.Width(word) > width {
				if line != "" {
					result = append(result, line)
					line = ""
				}
				chunk, remainder := splitWord(word, width)
				result = append(result, chunk)
				word = remainder
			}
			candidate := word
			if line != "" {
				candidate = line + " " + word
			}
			if lipgloss.Width(candidate) > width && line != "" {
				result = append(result, line)
				line = word
			} else {
				line = candidate
			}
		}
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

func splitWord(word string, width int) (string, string) {
	var chunk strings.Builder
	used := 0
	runes := []rune(word)
	for i, r := range runes {
		runeWidth := lipgloss.Width(string(r))
		if used+runeWidth > width && chunk.Len() > 0 {
			return chunk.String(), string(runes[i:])
		}
		chunk.WriteRune(r)
		used += runeWidth
	}
	return chunk.String(), ""
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
