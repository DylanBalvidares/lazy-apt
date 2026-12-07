package flatpak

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

const wideHeader = "Application\tName\tRef\tVersion\tBranch\tOrigin\tSize\tRuntime\n"
const wideList = wideHeader +
	"org.mozilla.firefox\tFirefox\tapp/org.mozilla.firefox/x86_64/stable\t128.0\tstable\tflathub\t250.3 MB\torg.freedesktop.Platform/x86_64/24.08\n" +
	"\tGNOME Application Platform version 45\truntime/org.gnome.Platform/x86_64/45\t45\t45\tflathub\t612.0 MB\t\n"

func TestParseListWideColumns(t *testing.T) {
	packages := parseList(wideList, true)
	if len(packages) != 2 {
		t.Fatalf("got %d packages: %#v", len(packages), packages)
	}
	firefox := packages[0]
	if firefox.ID != "app/org.mozilla.firefox/x86_64/stable" || firefox.Name != "Firefox" {
		t.Fatalf("unexpected package: %#v", firefox)
	}
	if firefox.DetailValue("rama") != "stable" || firefox.DetailValue("remoto") != "flathub" {
		t.Fatalf("missing metadata: %#v", firefox.Details)
	}
	if !strings.HasPrefix(firefox.DetailValue("runtime"), "org.freedesktop.Platform") {
		t.Fatalf("runtime = %q", firefox.DetailValue("runtime"))
	}
	runtime := packages[1]
	if runtime.Name != "GNOME Application Platform version 45" || runtime.DetailValue("tipo") != "runtime" {
		t.Fatalf("unexpected runtime: %#v", runtime)
	}
	if len(runtime.RiskFlags) == 0 {
		t.Fatal("shared runtime should carry a risk flag")
	}
}

func TestListFallsBackToNarrowColumns(t *testing.T) {
	narrowCommand := "flatpak list --system --columns=" + narrowColumns
	runner := &fakeRunner{outputs: map[string]string{
		narrowCommand: "Application\tName\tRef\tVersion\tBranch\tOrigin\tSize\norg.mozilla.firefox\tFirefox\tapp/org.mozilla.firefox/x86_64/stable\t128.0\tstable\tflathub\t250.3 MB\n",
	}}
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 1 || packages[0].Name != "Firefox" {
		t.Fatalf("packages = %#v", packages)
	}
	if packages[0].DetailValue("runtime") != "" {
		t.Fatalf("narrow columns should not invent a runtime: %#v", packages[0].Details)
	}
}

func TestListMarksUpdatesAndRunningApps(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		"flatpak list --system --columns=" + wideColumns:             wideList,
		"flatpak remote-ls --system --updates --columns=ref,version": "app/org.mozilla.firefox/x86_64/stable\t129.0\n",
		"flatpak ps --columns=application":                           "Application\norg.mozilla.firefox\n",
	}}
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !packages[0].Upgradable() || packages[0].CandidateVersion != "129.0" {
		t.Fatalf("firefox should be upgradable: %#v", packages[0])
	}
	if packages[0].DetailValue("en_ejecucion") != "sí" {
		t.Fatalf("running app not marked: %#v", packages[0].Details)
	}
	if packages[1].Upgradable() {
		t.Fatal("runtime should not be upgradable")
	}
}

func TestListSurvivesMissingOptionalCommands(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		"flatpak list --system --columns=" + wideColumns: wideList,
	}}
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatalf("optional commands must not fail the list: %v", err)
	}
	if len(packages) != 2 {
		t.Fatalf("packages = %#v", packages)
	}
}

func TestDetailReadsInfoOnDemand(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		"flatpak list --system --columns=" + wideColumns:              wideList,
		"flatpak info --system app/org.mozilla.firefox/x86_64/stable": "Ref: app/org.mozilla.firefox/x86_64/stable\nName: Firefox\nVersion: 128.0\nBranch: stable\nOrigin: flathub\nRuntime: org.freedesktop.Platform/x86_64/24.08\nInstalled size: 250.3 MB\nDescription: Navegador rápido y privado\n",
	}}
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, err := catalog.Detail(context.Background(), "app/org.mozilla.firefox/x86_64/stable")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Description != "Navegador rápido y privado" {
		t.Fatalf("description = %q", pkg.Description)
	}
	if pkg.Size != "250.3 MB" {
		t.Fatalf("size = %q", pkg.Size)
	}
}

func TestDetailFallsBackToListMetadata(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		"flatpak list --system --columns=" + wideColumns: wideList,
	}}
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, err := catalog.Detail(context.Background(), "app/org.mozilla.firefox/x86_64/stable")
	if err != nil {
		t.Fatalf("detail should fall back: %v", err)
	}
	if pkg.DetailValue("remoto") != "flathub" {
		t.Fatalf("metadata lost: %#v", pkg.Details)
	}
}

func TestFlatpakRiskPolicy(t *testing.T) {
	runtime := domain.Package{ID: "runtime/org.gnome.Platform/x86_64/45", Name: "Platform", Source: domain.SourceFlatpak}
	if risk := assessRisk(runtime, domain.OpRemove); risk.Level != domain.RiskWarn {
		t.Fatalf("runtime risk = %v, want warn", risk.Level)
	}
	runningApp := domain.Package{ID: "app/org.mozilla.firefox/x86_64/stable", Source: domain.SourceFlatpak, Details: []domain.Detail{{Key: "en_ejecucion", Value: "sí"}}}
	if risk := assessRisk(runningApp, domain.OpUpgrade); risk.Level != domain.RiskWarn {
		t.Fatalf("running app risk = %v, want warn", risk.Level)
	}
	app := domain.Package{ID: "app/org.mozilla.firefox/x86_64/stable", Source: domain.SourceFlatpak}
	if risk := assessRisk(app, domain.OpRemove); risk.Level != domain.RiskNone {
		t.Fatalf("idle app risk = %v, want none", risk.Level)
	}
	if risk := assessRisk(app, domain.OpPurge); risk.Level != domain.RiskWarn {
		t.Fatalf("purge risk = %v, want warn", risk.Level)
	}
	if risk := assessRisk(app, domain.OpRefresh); risk.Level != domain.RiskNone {
		t.Fatalf("refresh risk = %v, want none", risk.Level)
	}
}

func TestCommandsAndPurgeLabel(t *testing.T) {
	manager := NewManager(&fakeRunner{})
	ref := "app/org.mozilla.firefox/x86_64/stable"
	cases := map[domain.Operation][]string{
		domain.OpUpgrade: {"flatpak", "update", "--system", ref},
		domain.OpRemove:  {"flatpak", "uninstall", "--system", ref},
		domain.OpPurge:   {"flatpak", "uninstall", "--system", "--delete-data", ref},
		domain.OpRefresh: {"flatpak", "update", "--system", "--appstream"},
	}
	for op, want := range cases {
		argv, err := manager.Command(op, ref)
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(argv, " ")
		if !strings.HasSuffix(joined, strings.Join(want, " ")) {
			t.Fatalf("%s command = %q, want suffix %q", op, joined, strings.Join(want, " "))
		}
	}
	if manager.OperationLabel(domain.OpPurge) != "desinstalar y borrar datos" {
		t.Fatalf("purge label = %q", manager.OperationLabel(domain.OpPurge))
	}
	if _, err := manager.Command(domain.OpRemove, "-bad"); err == nil {
		t.Fatal("invalid ref accepted")
	}
}

func TestTranslatorEmitsFlatpakPhases(t *testing.T) {
	events := Translator{}.Translate("Installing 1/2…")
	var phase bool
	for _, event := range events {
		if event.Kind == domain.EventPhase && event.Text == "Instalando" && event.Modifying {
			phase = true
		}
	}
	if !phase {
		t.Fatalf("events = %#v", events)
	}
}
