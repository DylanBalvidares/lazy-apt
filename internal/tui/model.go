package tui

import (
	"context"
	"os"
	"os/exec"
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

type filterChoice struct {
	value string
	label string
	clear bool
}

type Model struct {
	packages      *service.Packages
	operations    *service.Operations
	all           []domain.Package
	visible       []domain.Package
	selected      int
	listScroll    int
	query         string
	searching     bool
	filter        service.Filter
	filterDraft   service.Filter
	filtering     bool
	filterTab     int
	filterCursor  [3]int
	filterScroll  int
	focus         panelFocus
	width         int
	height        int
	loading       bool
	spinner       int
	detail        *domain.Package
	detailCache   map[string]domain.Package
	detailErr     string
	detailLoading bool
	detailScroll  int
	modal         string
	modalScroll   int
	status        string
	statusTone    statusTone
	pendingOp     domain.Operation
	pending       domain.Package
	risk          service.Risk
	confirmText   string
	confirmBad    bool
	catalogFailed bool
	prepareID     uint64
	prepareCancel context.CancelFunc
}

type catalogMsg struct {
	packages []domain.Package
	err      error
}
type detailMsg struct {
	name string
	pkg  domain.Package
	err  error
}
type preparedMsg struct {
	id   uint64
	pkg  domain.Package
	risk service.Risk
	err  error
}
type operationDoneMsg struct{ err error }
type spinnerMsg struct{}

func NewModel(packages *service.Packages, operations *service.Operations) Model {
	return Model{
		packages:    packages,
		operations:  operations,
		loading:     true,
		detailCache: make(map[string]domain.Package),
		status:      "Cargando catálogo APT…",
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadCatalog(), tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerMsg{} }))
}

func (m Model) loadCatalog() tea.Cmd {
	return func() tea.Msg {
		packages, err := m.packages.List(context.Background())
		return catalogMsg{packages: packages, err: err}
	}
}

func (m Model) loadDetail(name string) tea.Cmd {
	return func() tea.Msg {
		pkg, err := m.packages.Detail(context.Background(), name)
		return detailMsg{name: name, pkg: pkg, err: err}
	}
}

func (m Model) prepare(ctx context.Context, id uint64, op domain.Operation, pkg domain.Package) tea.Cmd {
	return func() tea.Msg {
		if op != domain.OpUpdate {
			var err error
			pkg, err = m.packages.Detail(ctx, pkg.Name)
			if err != nil {
				return preparedMsg{id: id, err: err}
			}
		}
		if err := m.operations.Prepare(ctx, op, pkg.Name); err != nil {
			return preparedMsg{id: id, pkg: pkg, err: err}
		}
		return preparedMsg{id: id, pkg: pkg, risk: service.AssessRisk(pkg, op)}
	}
}

func (m Model) visiblePackages() []domain.Package {
	return service.SearchAndFilter(m.all, m.query, m.filter)
}

func (m *Model) refreshVisible() {
	oldName := m.selectedPackage().Name
	m.visible = m.visiblePackages()
	m.selected = 0
	if oldName != "" {
		for i, pkg := range m.visible {
			if pkg.Name == oldName {
				m.selected = i
				break
			}
		}
	}
	m.ensureListSelectionVisible()
}

func (m Model) selectedPackage() domain.Package {
	if m.selected < 0 || m.selected >= len(m.visible) {
		return domain.Package{}
	}
	return m.visible[m.selected]
}

func (m Model) packageCounts() (total, installed, upgradable int) {
	for _, pkg := range m.all {
		total++
		if pkg.Installed {
			installed++
		}
		if pkg.Upgradable {
			upgradable++
		}
	}
	return
}

func (m Model) filterChoices(tab int) []filterChoice {
	var choices []filterChoice
	switch tab {
	case 0:
		choices = []filterChoice{{value: "", label: "Todos"}, {value: "instalado", label: "Instalado"}, {value: "disponible", label: "Disponible"}, {value: "actualizable", label: "Actualizable"}}
	case 1:
		choices = []filterChoice{{value: "", label: "Todas las secciones"}}
		for _, value := range uniqueValues(m.all, func(p domain.Package) string { return p.Section }) {
			if value != "todas" {
				choices = append(choices, filterChoice{value: value, label: value})
			}
		}
	default:
		choices = []filterChoice{{value: "", label: "Todas las prioridades"}}
		for _, value := range uniqueValues(m.all, func(p domain.Package) string { return p.Priority }) {
			if value != "todas" {
				choices = append(choices, filterChoice{value: value, label: value})
			}
		}
	}
	return append(choices, filterChoice{label: "Limpiar todos los filtros", clear: true})
}

func uniqueValues(packages []domain.Package, pick func(domain.Package) string) []string {
	values := map[string]bool{}
	for _, pkg := range packages {
		if value := pick(pkg); value != "" {
			values[value] = true
		}
	}
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func filterValue(filter service.Filter, tab int) string {
	switch tab {
	case 0:
		return filter.Status
	case 1:
		return filter.Section
	default:
		return filter.Priority
	}
}

func (m *Model) setFilterValue(tab int, value string) {
	switch tab {
	case 0:
		m.filterDraft.Status = value
	case 1:
		m.filterDraft.Section = value
	default:
		m.filterDraft.Priority = value
	}
}

func (m *Model) setFilterCursor(tab int) {
	value := filterValue(m.filterDraft, tab)
	for i, choice := range m.filterChoices(tab) {
		if !choice.clear && choice.value == value {
			m.filterCursor[tab] = i
			m.ensureFilterCursorVisible()
			return
		}
	}
	m.filterCursor[tab] = 0
	m.ensureFilterCursorVisible()
}

func (m *Model) ensureFilterCursorVisible() {
	visible := m.filterViewportRows()
	if m.filterCursor[m.filterTab] < m.filterScroll {
		m.filterScroll = m.filterCursor[m.filterTab]
	}
	if m.filterCursor[m.filterTab] >= m.filterScroll+visible {
		m.filterScroll = m.filterCursor[m.filterTab] - visible + 1
	}
}

func (m *Model) beginFilters() {
	m.filterDraft = m.filter
	m.filterTab = 0
	m.filtering = true
	m.filterScroll = 0
	for tab := range m.filterCursor {
		m.setFilterCursor(tab)
	}
}

func (m *Model) moveFilterCursor(delta int) {
	choices := m.filterChoices(m.filterTab)
	index := m.filterCursor[m.filterTab] + delta
	if index < 0 {
		index = 0
	}
	if index >= len(choices) {
		index = len(choices) - 1
	}
	m.filterCursor[m.filterTab] = index
	m.ensureFilterCursorVisible()
}

func (m *Model) applyFilterChoice() tea.Cmd {
	choices := m.filterChoices(m.filterTab)
	index := m.filterCursor[m.filterTab]
	if index < 0 || index >= len(choices) {
		return nil
	}
	choice := choices[index]
	if choice.clear {
		m.filterDraft = service.Filter{}
	} else {
		m.setFilterValue(m.filterTab, choice.value)
	}
	m.filter = m.filterDraft
	m.filtering = false
	m.filterScroll = 0
	m.refreshVisible()
	m.status, m.statusTone = "Filtros aplicados", toneSuccess
	return m.selectCurrent()
}

func (m Model) choiceCount(tab int, choice filterChoice) int {
	if choice.clear {
		return 0
	}
	filter := m.filterDraft
	switch tab {
	case 0:
		filter.Status = choice.value
	case 1:
		filter.Section = choice.value
	default:
		filter.Priority = choice.value
	}
	return len(service.SearchAndFilter(m.all, m.query, filter))
}

func commandFor(op domain.Operation, name string) (*exec.Cmd, error) {
	args, err := operationArgs(op, name)
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.Command("apt-get", args...)
	} else {
		cmd = exec.Command("sudo", append([]string{"--", "apt-get"}, args...)...)
	}
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd, nil
}

func operationArgs(op domain.Operation, name string) ([]string, error) {
	args := []string{"-y"}
	switch op {
	case domain.OpUpdate:
		args = []string{"update"}
	case domain.OpInstall:
		args = append(args, "install", name)
	case domain.OpUpgrade:
		args = append(args, "install", "--only-upgrade", name)
	case domain.OpRemove:
		args = append(args, "remove", name)
	case domain.OpPurge:
		args = append(args, "purge", name)
	default:
		return nil, os.ErrInvalid
	}
	return args, nil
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
