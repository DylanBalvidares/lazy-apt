package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/service"
)

type stubManager struct {
	source    domain.Source
	available bool
	packages  []domain.Package
	err       error
}

func (s stubManager) Source() domain.Source { return s.source }
func (s stubManager) Available() bool       { return s.available }

func (s stubManager) ListInstalled(context.Context) ([]domain.Package, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.packages, nil
}

func (s stubManager) Detail(_ context.Context, id string) (domain.Package, error) {
	for _, pkg := range s.packages {
		if pkg.ID == id {
			return pkg, nil
		}
	}
	return domain.Package{}, errors.New("no encontrado")
}

func (s stubManager) Supports(domain.Operation) bool { return true }

func (s stubManager) OperationLabel(op domain.Operation) string {
	if op == domain.OpPurge {
		return "purgar o borrar datos"
	}
	return op.String()
}

func (s stubManager) Risk(domain.Package, domain.Operation) domain.Risk {
	return domain.Risk{Level: domain.RiskNone}
}

func (s stubManager) Command(op domain.Operation, id string) ([]string, error) {
	return []string{"tool", string(op), id}, nil
}

func (s stubManager) Prepare(context.Context, domain.Operation, string) error { return nil }

func (s stubManager) Start(context.Context, domain.Operation, string) (domain.Process, error) {
	return nil, errors.New("no implementado")
}

func fixturePackages() []domain.Package {
	return []domain.Package{
		{
			ID:               "openssl-very-long-package-name",
			Name:             "openssl-very-long-package-name",
			Source:           domain.SourceAPT,
			Status:           domain.StatusUpgradable,
			InstalledVersion: "3.0.4-1~deb13u1",
			CandidateVersion: "3.0.5-2~deb13u1",
			Summary:          "TLS toolkit",
			Description:      strings.Repeat("A long package description that should wrap at the available width. ", 30),
			Details: []domain.Detail{
				{Key: "seccion", Label: "Sección", Value: "libs"},
				{Key: "prioridad", Label: "Prioridad", Value: "optional"},
			},
			Dependencies: []string{"libc6", "libssl3"},
			Capabilities: []domain.Operation{domain.OpUpgrade, domain.OpRemove, domain.OpPurge, domain.OpRefresh},
		},
		{
			ID: "curl", Name: "curl", Source: domain.SourceAPT, Status: domain.StatusInstalled,
			InstalledVersion: "8.14.1", Summary: "command line tool",
			Details: []domain.Detail{{Key: "seccion", Label: "Sección", Value: "web"}},
		},
		{
			ID: "firefox", Name: "firefox", Source: domain.SourceFlatpak, Status: domain.StatusInstalled,
			InstalledVersion: "128.0", Summary: "Navegador",
			Details: []domain.Detail{{Key: "remoto", Label: "Remoto", Value: "flathub"}},
		},
	}
}

func fixtureService() *service.Service {
	packages := fixturePackages()
	return service.New(
		stubManager{source: domain.SourceAPT, available: true, packages: []domain.Package{packages[0], packages[1]}},
		stubManager{source: domain.SourceSnap, available: false},
		stubManager{source: domain.SourceFlatpak, available: true, packages: []domain.Package{packages[2]}},
	)
}

func fixtureModel(width, height int) Model {
	svc := fixtureService()
	m := NewModel(svc)
	m.snapshot = svc.Load(context.Background())
	m.loading = false
	m.width, m.height = width, height
	m.refreshMatches()
	m.selected = 0
	for i, pkg := range m.matches {
		if pkg.Name == "openssl-very-long-package-name" {
			m.selected = i
		}
	}
	pkg := m.selectedPackage()
	m.detail = &pkg
	m.detailCache[pkg.Key()] = pkg
	m.status = "Catálogo actualizado"
	m.statusTone = toneSuccess
	return m
}

func TestViewFitsSupportedTerminalSizes(t *testing.T) {
	sizes := []struct{ width, height int }{
		{40, 15},
		{60, 14},
		{60, 20},
		{79, 24},
		{80, 24},
		{119, 30},
		{120, 40},
		{200, 60},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			view := fixtureModel(size.width, size.height).View()
			assertFitsTerminal(t, view, size.width, size.height)
		})
	}
}

func TestPanelUsesRequestedOuterDimensions(t *testing.T) {
	for _, size := range []struct{ width, height int }{{40, 6}, {80, 20}, {120, 36}} {
		panel := renderPanel("Título", []string{"una línea larga que debe recortarse", "otra línea"}, size.width, size.height, true)
		lines := strings.Split(panel, "\n")
		if len(lines) != size.height {
			t.Errorf("panel height = %d, want %d", len(lines), size.height)
		}
		for row, line := range lines {
			if width := lipgloss.Width(line); width != size.width {
				t.Errorf("panel row %d width = %d, want %d", row, width, size.width)
			}
		}
	}
}

func TestFilterChangesAreDraftUntilEnter(t *testing.T) {
	m := fixtureModel(100, 30)
	m.beginFilters()
	originalSource := m.filter.Source
	originalStatus := m.filter.Status
	m.moveFilterCursor(1)
	if m.filter.Source != originalSource || m.filter.Status != originalStatus {
		t.Fatal("moving the filter cursor changed the applied filter")
	}
	if !m.filtering {
		t.Fatal("filter modal closed before applying")
	}
	m.applyFilterChoice()
	if m.filtering {
		t.Fatal("filter modal remained open after applying")
	}
	if m.filter.Source != domain.SourceAPT {
		t.Fatalf("applied source filter = %q, want apt", m.filter.Source)
	}
}

func TestFilterEscapeDoesNotApplyDraft(t *testing.T) {
	m := fixtureModel(100, 30)
	m.filter = service.Filter{Source: domain.SourceFlatpak}
	m.beginFilters()
	m.moveFilterCursor(1)
	m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.filter.Source != domain.SourceFlatpak {
		t.Fatalf("Esc applied draft filter: %#v", m.filter)
	}
	if m.filtering {
		t.Fatal("Esc did not close filter modal")
	}
}

func TestFilterMarksUnavailableManagers(t *testing.T) {
	m := fixtureModel(100, 30)
	m.beginFilters()
	tab := m.currentFilterTab()
	var snap filterValue
	for _, choice := range tab.values {
		if choice.value == string(domain.SourceSnap) {
			snap = choice
		}
	}
	if !snap.disabled {
		t.Fatal("snap should be marked as unavailable")
	}
}

func TestModalViewsFitSupportedTerminals(t *testing.T) {
	sizes := []struct{ width, height int }{{40, 15}, {80, 24}, {120, 40}, {200, 60}}
	for _, size := range sizes {
		for _, modal := range []string{"checking", "confirm", "confirmName", "blocked"} {
			t.Run(fmt.Sprintf("%s-%dx%d", modal, size.width, size.height), func(t *testing.T) {
				m := fixtureModel(size.width, size.height)
				m.modal = modal
				m.pendingOp = domain.OpPurge
				m.pending = m.selectedPackage()
				m.risk = domain.Risk{Level: domain.RiskWarn, Reasons: []string{"prioridad important", strings.Repeat("advertencia de riesgo ", 8)}}
				if modal == "blocked" {
					m.risk = domain.Risk{Level: domain.RiskBlock, Reasons: []string{"Essential y Protected: operación bloqueada"}}
				}
				assertFitsTerminal(t, m.View(), size.width, size.height)
			})
		}
		t.Run(fmt.Sprintf("filters-%dx%d", size.width, size.height), func(t *testing.T) {
			m := fixtureModel(size.width, size.height)
			for i := 0; i < 80; i++ {
				pkg := domain.Package{
					ID: fmt.Sprintf("package-%03d", i), Name: fmt.Sprintf("package-%03d", i),
					Source:  domain.SourceAPT,
					Details: []domain.Detail{{Key: "seccion", Label: "Sección", Value: fmt.Sprintf("section-%03d", i)}},
				}
				m.snapshot.Packages = append(m.snapshot.Packages, pkg)
			}
			m.snapshot.Index = service.NewIndex(m.snapshot.Packages)
			m.refreshMatches()
			m.beginFilters()
			m.filterTab = 2
			m.setFilterCursor(m.currentFilterTab())
			assertFitsTerminal(t, m.View(), size.width, size.height)
		})
	}
}

func TestFocusNavigationAndSearchClear(t *testing.T) {
	m := fixtureModel(100, 30)
	m.handleKey(tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != focusDetail {
		t.Fatal("Tab did not move focus to detail")
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
	if m.detailScroll == 0 {
		t.Fatal("down arrow did not scroll focused detail")
	}
	m.searching = true
	m.query = "openssl"
	m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlU})
	if m.query != "" {
		t.Fatalf("Ctrl+U left query %q", m.query)
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.matches) != len(m.snapshot.Packages) {
		t.Fatalf("clearing the search left %d matches", len(m.matches))
	}
}

func TestSearchAndFiltersResetSelection(t *testing.T) {
	m := fixtureModel(100, 30)
	m.selected = 2
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("fire")})
	if m.selected != 0 {
		t.Fatalf("search did not reset selection: %d", m.selected)
	}
	if len(m.matches) != 1 || m.matches[0].Name != "firefox" {
		t.Fatalf("matches = %#v", m.matches)
	}
}

func TestNoInstallShortcut(t *testing.T) {
	m := fixtureModel(100, 30)
	before := m.prepareID
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if m.prepareID != before || m.modal != "" {
		t.Fatal("install shortcut still triggers an operation")
	}
}

func TestDetailWithoutDescriptionShowsFallback(t *testing.T) {
	pkg := domain.Package{ID: "novato", Name: "novato", Source: domain.SourceAPT, Status: domain.StatusInstalled}
	lines := strings.Join(fixtureModel(120, 40).detailLinesFor(pkg, 80), "\n")
	if !strings.Contains(lines, "Sin descripción disponible") {
		t.Fatalf("missing fallback text:\n%s", lines)
	}
}

func TestEscapeCancelsChecking(t *testing.T) {
	m := fixtureModel(100, 30)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.modal = "checking"
	m.pending = m.selectedPackage()
	m.prepareCancel = cancel
	m.handleModalKey("esc", tea.KeyMsg{Type: tea.KeyEsc})
	if m.modal != "" {
		t.Fatal("Esc did not close checking modal")
	}
	if ctx.Err() == nil {
		t.Fatal("Esc did not cancel preparation context")
	}
}

func TestPreparedRiskSelectsConfirmationModal(t *testing.T) {
	cases := []struct {
		name string
		risk domain.Risk
		want string
	}{
		{name: "normal", risk: domain.Risk{Level: domain.RiskNone}, want: "confirm"},
		{name: "warning", risk: domain.Risk{Level: domain.RiskWarn, Reasons: []string{"prioridad required"}}, want: "confirmName"},
		{name: "blocked", risk: domain.Risk{Level: domain.RiskBlock, Reasons: []string{"Essential"}}, want: "blocked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fixtureModel(100, 30)
			m.prepareID = 1
			m.modal = "checking"
			updated, _ := m.Update(preparedMsg{id: 1, pkg: domain.Package{ID: "demo", Name: "demo", Source: domain.SourceAPT}, risk: tc.risk})
			if got := updated.(Model).modal; got != tc.want {
				t.Fatalf("modal = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConfirmModalShowsExactCommand(t *testing.T) {
	m := fixtureModel(120, 40)
	m.modal = "confirm"
	m.pendingOp = domain.OpRemove
	m.pending = m.selectedPackage()
	_, body := m.modalContent()
	if !strings.Contains(strings.Join(body, "\n"), "tool remove "+m.pending.ID) {
		t.Fatalf("command missing from modal:\n%s", strings.Join(body, "\n"))
	}
}

func bigModel(t *testing.T) Model {
	t.Helper()
	m := fixtureModel(100, 40)
	packages := make([]domain.Package, 0, 60)
	for i := 0; i < 60; i++ {
		packages = append(packages, domain.Package{
			ID: fmt.Sprintf("pkg-%02d", i), Name: fmt.Sprintf("pkg-%02d", i),
			Source: domain.SourceAPT, Status: domain.StatusInstalled,
		})
	}
	m.snapshot.Packages = packages
	m.snapshot.Index = service.NewIndex(packages)
	m.pageSize = 10
	m.refreshMatches()
	m.selected = 0
	m.listScroll = 0
	return m
}

func TestPaginationShowsCurrentPageAndTotal(t *testing.T) {
	m := bigModel(t)
	page := m.currentPage()
	if page.Page != 1 || page.TotalPages != 6 || page.Total != 60 || len(page.Items) != 10 {
		t.Fatalf("page = %#v", page)
	}
	view := m.listView(80, 20)
	if !strings.Contains(view, "Página 1/6") {
		t.Fatalf("page indicator missing:\n%s", view)
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyPgDown})
	if page = m.currentPage(); page.Page != 2 || m.selected != 10 {
		t.Fatalf("after PgDn: page=%#v selected=%d", page, m.selected)
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyEnd})
	if page = m.currentPage(); page.Page != 6 || m.selected != 59 {
		t.Fatalf("after End: page=%#v selected=%d", page, m.selected)
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyHome})
	if page = m.currentPage(); page.Page != 1 || m.selected != 0 {
		t.Fatalf("after Home: page=%#v selected=%d", page, m.selected)
	}
}

func TestSearchAndFilterResetPagination(t *testing.T) {
	m := bigModel(t)
	m.selected = 25
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("pkg")})
	if page := m.currentPage(); page.Page != 1 || m.selected != 0 {
		t.Fatalf("search did not reset the page: %#v selected=%d", page, m.selected)
	}

	m = bigModel(t)
	m.selected = 25
	m.beginFilters()
	m.applyFilterChoice()
	if page := m.currentPage(); page.Page != 1 || m.selected != 0 {
		t.Fatalf("filter did not reset the page: %#v selected=%d", page, m.selected)
	}
}

func TestManagerRailTracksManagerState(t *testing.T) {
	m := fixtureModel(100, 30)
	rail := m.managerRail()
	for _, want := range []string{"apt 2", "flat 1", "snap", "no disponible"} {
		if !strings.Contains(rail, want) {
			t.Fatalf("rail missing %q: %q", want, rail)
		}
	}
	m.width = 71
	if rail := m.managerRail(); rail != "" {
		t.Fatalf("rail should fold on narrow terminals: %q", rail)
	}
	m.width = 100
	m.height = 17
	if rail := m.managerRail(); rail != "" {
		t.Fatalf("rail should fold on short terminals: %q", rail)
	}
}

func TestManagerRailHiddenWhenAllManagersFail(t *testing.T) {
	m := fixtureModel(100, 30)
	m.snapshot.Sources = []service.SourceState{
		{Source: domain.SourceAPT},
		{Source: domain.SourceSnap},
		{Source: domain.SourceFlatpak},
	}
	if rail := m.managerRail(); rail != "" {
		t.Fatalf("rail shown without available managers: %q", rail)
	}
}

func TestHeaderDropsInstalledCounter(t *testing.T) {
	m := fixtureModel(100, 30)
	header := m.headerView(false)
	if !strings.Contains(header, "3 paquetes · 1 actualizables") {
		t.Fatalf("header = %q", header)
	}
	if strings.Contains(header, "1 instalados") {
		t.Fatalf("header still counts installed packages: %q", header)
	}
}

func TestListTitleShowsVisibleRange(t *testing.T) {
	m := bigModel(t)
	if view := m.listView(80, 20); !strings.Contains(view, "Página 1/6 · 1–10 de 60") {
		t.Fatalf("first page range missing:\n%s", view)
	}
	m.selected = 10
	if view := m.listView(80, 20); !strings.Contains(view, "Página 2/6 · 11–20 de 60") {
		t.Fatalf("second page range missing:\n%s", view)
	}
}

func TestRowsShowStableSourceColumn(t *testing.T) {
	m := fixtureModel(100, 30)
	rows := map[domain.Source]string{}
	for _, pkg := range m.matches {
		if _, ok := rows[pkg.Source]; !ok {
			rows[pkg.Source] = m.packageRow(pkg, false, 70)
		}
	}
	for _, want := range []struct {
		source domain.Source
		label  string
	}{
		{domain.SourceAPT, "apt"},
		{domain.SourceFlatpak, "flat"},
	} {
		row, ok := rows[want.source]
		if !ok {
			t.Fatalf("missing row for %s", want.source)
		}
		if !strings.Contains(row, want.label) {
			t.Fatalf("row for %s missing source label %q: %q", want.source, want.label, row)
		}
		if lipgloss.Width(row) > 70 {
			t.Fatalf("row for %s overflows: %q", want.source, row)
		}
	}
}

func TestDetailIdentityStaysVisibleWhileScrolling(t *testing.T) {
	m := fixtureModel(100, 30)
	m.detailScroll = 1000
	view := m.View()
	for _, want := range []string{"Instalada", "Candidata", "openssl"} {
		if !strings.Contains(view, want) {
			t.Fatalf("fixed detail identity missing %q:\n%s", want, view)
		}
	}
}

func TestFilterViewShowsCategoriesAndReasons(t *testing.T) {
	m := fixtureModel(100, 30)
	m.beginFilters()
	view := m.filterView()
	for _, want := range []string{"Gestor", "Estado", "✓", "no disponible en el sistema"} {
		if !strings.Contains(view, want) {
			t.Fatalf("filter view missing %q:\n%s", want, view)
		}
	}
}

func TestEmptyStatesDistinguishCatalogAndFilters(t *testing.T) {
	m := fixtureModel(100, 30)
	m.filter = service.Filter{Source: domain.SourceSnap}
	m.refreshMatches()
	if view := m.listView(80, 20); !strings.Contains(view, "Ningún paquete coincide") {
		t.Fatalf("filtered empty state missing:\n%s", view)
	}
	m.filter = service.Filter{}
	m.snapshot = service.Snapshot{Index: service.NewIndex(nil)}
	m.refreshMatches()
	if view := m.listView(80, 20); !strings.Contains(view, "No hay paquetes instalados en los gestores disponibles") {
		t.Fatalf("empty catalog state missing:\n%s", view)
	}
	m.catalogFailed = true
	if view := m.listView(80, 20); !strings.Contains(view, "Ningún gestor disponible") {
		t.Fatalf("no-manager state missing:\n%s", view)
	}
}

func assertFitsTerminal(t *testing.T, view string, width, height int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		t.Fatalf("rendered %d rows, terminal has %d", len(lines), height)
	}
	for i, line := range lines {
		if lineWidth := lipgloss.Width(line); lineWidth > width {
			t.Fatalf("row %d is %d columns, terminal has %d", i, lineWidth, width)
		}
	}
}
