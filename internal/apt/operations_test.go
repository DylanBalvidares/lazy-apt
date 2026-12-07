package apt

import (
	"reflect"
	"testing"

	"lazy-apt/internal/domain"
)

func TestArgumentsNeverInstallNewPackages(t *testing.T) {
	cases := []struct {
		op   domain.Operation
		want []string
	}{
		{domain.OpUpgrade, []string{"install", "--only-upgrade", "demo"}},
		{domain.OpRemove, []string{"remove", "demo"}},
		{domain.OpPurge, []string{"purge", "demo"}},
		{domain.OpRefresh, []string{"update"}},
	}
	for _, tc := range cases {
		got, err := arguments(tc.op, "demo")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.op, got, tc.want)
		}
	}
	if _, err := arguments(domain.OpRemove, "--purge"); err == nil {
		t.Fatal("expected invalid package name error")
	}
	if _, err := arguments(domain.Operation("install"), "demo"); err == nil {
		t.Fatal("install must not be supported")
	}
}

func TestManagerCommandShowsElevation(t *testing.T) {
	manager := NewManager(installedCatalog())
	argv, err := manager.Command(domain.OpRemove, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := argv[len(argv)-3:]; !reflect.DeepEqual(got, []string{"apt-get", "remove", "demo"}) {
		t.Fatalf("unexpected command tail: %v", argv)
	}
	if len(argv) < 3 {
		t.Fatalf("expected elevated command, got %v", argv)
	}
}

func TestAPTRiskPolicy(t *testing.T) {
	essential := domain.Package{ID: "systemd", Source: domain.SourceAPT, Details: []domain.Detail{{Key: "essential", Value: "sí"}, {Key: "prioridad", Value: "required"}}}
	if risk := assessRisk(essential, domain.OpUpgrade); risk.Level != domain.RiskBlock {
		t.Fatalf("essential risk = %v, want block", risk.Level)
	}
	critical := domain.Package{ID: "libc6", Source: domain.SourceAPT, Details: []domain.Detail{{Key: "prioridad", Value: "required"}}}
	if risk := assessRisk(critical, domain.OpPurge); risk.Level != domain.RiskWarn || len(risk.Reasons) != 1 {
		t.Fatalf("required priority risk = %#v", risk)
	}
	normal := domain.Package{ID: "curl", Source: domain.SourceAPT, Details: []domain.Detail{{Key: "prioridad", Value: "optional"}}}
	if risk := assessRisk(normal, domain.OpRemove); risk.Level != domain.RiskNone {
		t.Fatalf("normal risk = %v", risk.Level)
	}
	if risk := assessRisk(essential, domain.OpRefresh); risk.Level != domain.RiskNone {
		t.Fatalf("refresh should not carry package risk: %v", risk.Level)
	}
}
