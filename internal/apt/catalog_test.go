package apt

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

const installedKey = "dpkg-query -W -f=" + installedFormat

func installedCatalog() *fakeRunner {
	return &fakeRunner{outputs: map[string]string{
		installedKey:            "demo\tii \t1.0\tutils\timportant\tno\tno\t42\tDemo package\nremoved\trc \t0.9\told\toptional\tno\tno\t10\tRemoved package\n",
		"apt list --upgradable": "Listing... Done\ndemo/stable 2.0 amd64 [upgradable from: 1.0]\n",
	}}
}

func TestListReturnsOnlyInstalledPackages(t *testing.T) {
	catalog := NewCatalog(installedCatalog())
	packages, err := catalog.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 1 {
		t.Fatalf("got %d packages, want 1: %#v", len(packages), packages)
	}
	got := packages[0]
	if got.ID != "demo" || got.Name != "demo" || got.Source != domain.SourceAPT {
		t.Fatalf("unexpected package identity: %#v", got)
	}
	if got.InstalledVersion != "1.0" || got.CandidateVersion != "2.0" || !got.Upgradable() {
		t.Fatalf("unexpected versions/status: %#v", got)
	}
	if got.Summary != "Demo package" {
		t.Fatalf("summary = %q", got.Summary)
	}
	if got.DetailValue("seccion") != "utils" || got.DetailValue("prioridad") != "important" {
		t.Fatalf("missing APT metadata: %#v", got.Details)
	}
	if got.Size != "42 KiB" {
		t.Fatalf("size = %q, want 42 KiB", got.Size)
	}
	if len(got.Capabilities) == 0 {
		t.Fatal("expected APT capabilities")
	}
}

func TestListDegradesWhenUpgradableFails(t *testing.T) {
	runner := installedCatalog()
	delete(runner.outputs, "apt list --upgradable")
	packages, err := NewCatalog(runner).List(context.Background())
	if err != nil {
		t.Fatalf("List should not fail without upgrade data: %v", err)
	}
	if len(packages) != 1 || packages[0].Upgradable() {
		t.Fatalf("unexpected packages: %#v", packages)
	}
	if packages[0].CandidateVersion != "1.0" {
		t.Fatalf("candidate = %q, want installed version", packages[0].CandidateVersion)
	}
}

func TestDetailPrefersCandidateStanzaAndMergesDependencies(t *testing.T) {
	runner := installedCatalog()
	runner.outputs["apt-cache show demo"] = "Package: demo\nVersion: 2.0\nSection: utils\nPriority: optional\nArchitecture: amd64\nDepends: libc6, libssl3\nDescription: New summary\n New description\n\nPackage: demo\nVersion: 1.0\nSection: utils\nPriority: optional\nDescription: Old summary\n Old description\n"
	runner.outputs["apt-cache policy demo"] = "demo:\n  Installed: 1.0\n  Candidate: 2.0\n"
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, err := catalog.Detail(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Description != "New summary\nNew description" {
		t.Fatalf("description = %q", pkg.Description)
	}
	if pkg.Summary != "New summary" {
		t.Fatalf("summary = %q", pkg.Summary)
	}
	if len(pkg.Dependencies) != 2 || pkg.Dependencies[0] != "libc6" {
		t.Fatalf("dependencies = %#v", pkg.Dependencies)
	}
	if pkg.CandidateVersion != "2.0" {
		t.Fatalf("candidate = %q", pkg.CandidateVersion)
	}
}

func TestDetailDoesNotOverwriteDescriptionWithEmptyValues(t *testing.T) {
	runner := installedCatalog()
	runner.outputs["apt-cache show demo"] = "Package: demo\nVersion: 2.0\nSection: utils\nDescription: Rich summary\n Rich description\n"
	runner.outputs["apt-cache policy demo"] = "demo:\n  Candidate: 2.0\n"
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	first, err := catalog.Detail(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if first.Description == "" {
		t.Fatal("first detail lost the description")
	}

	runner.outputs["apt-cache show demo"] = "Package: demo\nVersion: 2.0\nSection: utils\n"
	second, err := catalog.Detail(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if second.Description != first.Description {
		t.Fatalf("empty detail overwrote description: %q", second.Description)
	}
	if second.Summary != first.Summary {
		t.Fatalf("empty detail overwrote summary: %q", second.Summary)
	}
}

func TestDetailKeepsInstalledSummaryWithoutDescription(t *testing.T) {
	runner := installedCatalog()
	runner.outputs["apt-cache show demo"] = "Package: demo\nVersion: 1.0\nSection: utils\n"
	runner.outputs["apt-cache policy demo"] = "demo:\n  Candidate: (none)\n"
	catalog := NewCatalog(runner)
	if _, err := catalog.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	pkg, err := catalog.Detail(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Description != "" {
		t.Fatalf("description = %q, want empty", pkg.Description)
	}
	if pkg.Summary != "Demo package" {
		t.Fatalf("summary = %q, want installed summary", pkg.Summary)
	}
}

func TestValidPackageName(t *testing.T) {
	for _, name := range []string{"libc6", "foo-bar:amd64", "x11+utils.1"} {
		if !validPackageName(name) {
			t.Errorf("%q should be valid", name)
		}
	}
	for _, name := range []string{"", "--option", "foo bar", "x;rm"} {
		if validPackageName(name) {
			t.Errorf("%q should be invalid", name)
		}
	}
}
