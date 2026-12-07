package snap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"lazy-apt/internal/domain"
)

type fakeRunner struct{ outputs map[string]string }

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	value, ok := f.outputs[key]
	if !ok {
		return nil, errors.New("unexpected command: " + key)
	}
	return []byte(value), nil
}

const listOutput = `Name      Version   Rev    Tracking       Publisher   Notes
bare      1.0       5      latest/stable  canonical✓  base
firefox   128.0-2   4650   latest/stable  mozilla✓    -
snapd     2.63      21759  latest/stable  canonical✓  snapd
code      1.90      150    latest/stable  vscode✓     classic
`

func TestParseListExtractsSystemMetadata(t *testing.T) {
	packages := parseList(listOutput)
	if len(packages) != 4 {
		t.Fatalf("got %d packages", len(packages))
	}
	firefox := packages[1]
	if firefox.ID != "firefox" || firefox.InstalledVersion != "128.0-2" || firefox.Source != domain.SourceSnap {
		t.Fatalf("unexpected package: %#v", firefox)
	}
	if firefox.DetailValue("canal") != "latest/stable" || firefox.DetailValue("revision") != "4650" {
		t.Fatalf("missing metadata: %#v", firefox.Details)
	}
	if firefox.DetailValue("notas") != "" {
		t.Fatalf("dash notes should be empty: %q", firefox.DetailValue("notas"))
	}
	if packages[0].DetailValue("notas") != "base" {
		t.Fatalf("base note missing: %#v", packages[0].Details)
	}
	if packages[3].DetailValue("notas") != "classic" {
		t.Fatalf("classic note missing: %#v", packages[3].Details)
	}
}

func TestListMarksSnapUpdates(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		"snap list":           listOutput,
		"snap refresh --list": "Name     Version  Rev   Size   Publisher  Notes\nfirefox  129.0    4750  250MB  mozilla✓   -\n",
	}}
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if packages[1].CandidateVersion != "129.0" || !packages[1].Upgradable() {
		t.Fatalf("firefox should be upgradable: %#v", packages[1])
	}
	if packages[0].Upgradable() {
		t.Fatal("bare should stay installed")
	}
}

func TestListSurvivesRefreshListFailure(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{"snap list": listOutput}}
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatalf("List should not fail without update data: %v", err)
	}
	for _, pkg := range packages {
		if pkg.Upgradable() {
			t.Fatalf("unexpected upgrade: %#v", pkg)
		}
	}
}

func TestDetailUsesLocalFallbackWhenInfoFails(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{"snap list": listOutput}}
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, err := catalog.Detail(context.Background(), "firefox")
	if err != nil {
		t.Fatalf("detail should fall back to local metadata: %v", err)
	}
	if pkg.DetailValue("canal") != "latest/stable" {
		t.Fatalf("local metadata lost: %#v", pkg)
	}
}

func TestParseInfoReadsSummaryAndDescription(t *testing.T) {
	raw := `name: firefox
summary: Mozilla Firefox web browser
publisher: Mozilla
description: |
  Firefox is a fast browser.

  It respects your privacy.
tracking: latest/stable
installed: 128.0-2 (4650)
`
	summary, description := parseInfo(raw)
	if summary != "Mozilla Firefox web browser" {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(description, "fast browser") || !strings.Contains(description, "privacy") {
		t.Fatalf("description = %q", description)
	}
	if strings.Contains(description, "tracking") {
		t.Fatalf("description swallowed the next field: %q", description)
	}
}

func TestSystemAndClassicSnapsRisk(t *testing.T) {
	snapd := domain.Package{ID: "snapd", Name: "snapd", Source: domain.SourceSnap}
	if risk := assessRisk(snapd, domain.OpRemove); risk.Level != domain.RiskBlock {
		t.Fatalf("snapd risk = %v, want block", risk.Level)
	}
	gnome := domain.Package{ID: "gnome-42-2204", Name: "gnome-42-2204", Source: domain.SourceSnap}
	if risk := assessRisk(gnome, domain.OpPurge); risk.Level != domain.RiskBlock {
		t.Fatalf("content snap risk = %v, want block", risk.Level)
	}
	classic := domain.Package{ID: "code", Name: "code", Source: domain.SourceSnap, Details: []domain.Detail{{Key: "notas", Value: "classic"}}}
	if risk := assessRisk(classic, domain.OpRemove); risk.Level != domain.RiskWarn {
		t.Fatalf("classic risk = %v, want warn", risk.Level)
	}
	purge := domain.Package{ID: "firefox", Name: "firefox", Source: domain.SourceSnap}
	if risk := assessRisk(purge, domain.OpPurge); risk.Level != domain.RiskWarn || len(risk.Reasons) != 1 {
		t.Fatalf("purge risk = %#v", risk)
	}
	if risk := assessRisk(purge, domain.OpUpgrade); risk.Level != domain.RiskNone {
		t.Fatalf("refresh risk = %v", risk.Level)
	}
}

func TestCommandsAndUnsupportedRefresh(t *testing.T) {
	manager := NewManager(&fakeRunner{})
	cases := map[domain.Operation]string{
		domain.OpUpgrade: "snap refresh firefox",
		domain.OpRemove:  "snap remove firefox",
		domain.OpPurge:   "snap remove --purge firefox",
	}
	for op, want := range cases {
		argv, err := manager.Command(op, "firefox")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(argv, " "); !strings.HasSuffix(got, want) {
			t.Fatalf("%s command = %q, want suffix %q", op, got, want)
		}
	}
	if _, err := manager.Command(domain.OpRefresh, ""); err == nil {
		t.Fatal("snap refresh metadata must be unsupported")
	}
	if manager.Supports(domain.OpRefresh) {
		t.Fatal("Supports(OpRefresh) = true")
	}
	if manager.OperationLabel(domain.OpPurge) != "eliminar sin snapshot" {
		t.Fatalf("purge label = %q", manager.OperationLabel(domain.OpPurge))
	}
}

func TestTranslatorEmitsPhasesAndProgress(t *testing.T) {
	events := Translator{}.Translate("2026-01-01T00:00:00Z Install snap \"firefox\" (4750) from channel \"latest/stable\" 45%")
	var phase, progress bool
	for _, event := range events {
		if event.Kind == domain.EventPhase && event.Text == "Instalando snap" && event.Modifying {
			phase = true
		}
		if event.Kind == domain.EventProgress && event.Determined && event.Progress > 0.4 {
			progress = true
		}
	}
	if !phase || !progress {
		t.Fatalf("events = %#v", events)
	}
}
