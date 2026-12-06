package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/service"
)

func fixtureModel(width, height int) Model {
	pkg := domain.Package{
		Name:             "openssl-very-long-package-name",
		Installed:        true,
		Upgradable:       true,
		InstalledVersion: "3.0.4-1~deb13u1",
		CandidateVersion: "3.0.5-2~deb13u1",
		Section:          "libs",
		Priority:         "optional",
		Depends:          "libc6, libssl3, zlib1g",
		Description:      strings.Repeat("A long package description that should wrap at the available width. ", 30),
		Essential:        false,
	}
	return Model{
		all:         []domain.Package{pkg, {Name: "curl", Installed: true, InstalledVersion: "8.14.1", Section: "web", Priority: "optional"}},
		visible:     []domain.Package{pkg, {Name: "curl", Installed: true, InstalledVersion: "8.14.1", Section: "web", Priority: "optional"}},
		selected:    0,
		width:       width,
		height:      height,
		detail:      &pkg,
		detailCache: map[string]domain.Package{pkg.Name: pkg},
		status:      "Catálogo actualizado",
		statusTone:  toneSuccess,
	}
}

func TestViewFitsSupportedTerminalSizes(t *testing.T) {
	sizes := []struct{ width, height int }{
		{40, 15},
		{80, 24},
		{120, 40},
		{200, 60},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			view := fixtureModel(size.width, size.height).View()
			lines := strings.Split(view, "\n")
			if len(lines) > size.height {
				t.Fatalf("rendered %d rows, terminal has %d", len(lines), size.height)
			}
			for row, line := range lines {
				if width := lipgloss.Width(line); width > size.width {
					t.Errorf("row %d is %d columns, terminal has %d: %q", row, width, size.width, line)
				}
			}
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
	original := m.filter
	m.moveFilterCursor(1)
	if m.filter != original {
		t.Fatal("moving the filter cursor changed the applied filter")
	}
	if !m.filtering {
		t.Fatal("filter modal closed before applying")
	}
	m.applyFilterChoice()
	if m.filtering {
		t.Fatal("filter modal remained open after applying")
	}
}

func TestFilterEscapeDoesNotApplyDraft(t *testing.T) {
	m := fixtureModel(100, 30)
	m.filter = service.Filter{Section: "libs"}
	m.beginFilters()
	m.filterTab = 1
	m.setFilterCursor(1)
	m.moveFilterCursor(1)
	m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	expected := service.Filter{Section: "libs"}
	if m.filter != expected {
		t.Fatalf("Esc applied draft filter: got %#v", m.filter)
	}
	if m.filtering {
		t.Fatal("Esc did not close filter modal")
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
				m.risk = service.Risk{Level: domain.RiskWarn, Reasons: []string{"prioridad important", strings.Repeat("advertencia de riesgo ", 8)}}
				if modal == "blocked" {
					m.risk = service.Risk{Level: domain.RiskBlock, Reasons: []string{"Essential y Protected: operación bloqueada"}}
				}
				assertFitsTerminal(t, m.View(), size.width, size.height)
			})
		}
		t.Run(fmt.Sprintf("filters-%dx%d", size.width, size.height), func(t *testing.T) {
			m := fixtureModel(size.width, size.height)
			for i := 0; i < 80; i++ {
				pkg := domain.Package{Name: fmt.Sprintf("package-%03d", i), Section: fmt.Sprintf("section-%03d", i), Priority: "optional"}
				m.all = append(m.all, pkg)
			}
			m.beginFilters()
			m.filterTab = 1
			m.setFilterCursor(1)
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
}

func TestEscapeCancelsChecking(t *testing.T) {
	m := fixtureModel(100, 30)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.modal = "checking"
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
		pkg  domain.Package
		want string
	}{
		{name: "normal", pkg: domain.Package{Name: "demo"}, want: "confirm"},
		{name: "required priority", pkg: domain.Package{Name: "libc6", Priority: "required"}, want: "confirmName"},
		{name: "essential", pkg: domain.Package{Name: "systemd", Essential: true}, want: "blocked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fixtureModel(100, 30)
			m.prepareID = 1
			m.modal = "checking"
			updated, _ := m.Update(preparedMsg{
				id:   1,
				pkg:  tc.pkg,
				risk: service.AssessRisk(tc.pkg, domain.OpRemove),
			})
			got := updated.(Model).modal
			if got != tc.want {
				t.Fatalf("modal = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommandDescriptionMatchesExecutedArguments(t *testing.T) {
	for _, tc := range []struct {
		op   domain.Operation
		name string
	}{
		{op: domain.OpUpdate},
		{op: domain.OpInstall, name: "demo"},
		{op: domain.OpUpgrade, name: "demo"},
		{op: domain.OpRemove, name: "demo"},
		{op: domain.OpPurge, name: "demo"},
	} {
		cmd, err := commandFor(tc.op, tc.name)
		if err != nil {
			t.Fatalf("commandFor(%q): %v", tc.op, err)
		}
		if got, want := commandDescription(tc.op, tc.name), strings.Join(cmd.Args, " "); got != want {
			t.Errorf("command description = %q, want %q", got, want)
		}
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
