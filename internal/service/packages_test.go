package service

import (
	"testing"

	"lazy-apt/internal/domain"
)

func TestSearchAndFilter(t *testing.T) {
	packages := []domain.Package{
		{Name: "zlib", ShortDescription: "compression library", Installed: true, Section: "libs", Priority: "optional"},
		{Name: "bash", ShortDescription: "GNU shell", Installed: true, Upgradable: true, Section: "shells", Priority: "required"},
		{Name: "demo", ShortDescription: "Compression demo", Section: "utils", Priority: "optional"},
	}
	got := SearchAndFilter(packages, "COMPRESS", Filter{Section: "utils", Status: "disponible"})
	if len(got) != 1 || got[0].Name != "demo" {
		t.Fatalf("unexpected result: %#v", got)
	}
	got = SearchAndFilter(packages, "", Filter{Status: "actualizable"})
	if len(got) != 1 || got[0].Name != "bash" {
		t.Fatalf("unexpected status result: %#v", got)
	}
}

func TestAssessRisk(t *testing.T) {
	blocked := AssessRisk(domain.Package{Name: "systemd", Essential: true}, domain.OpRemove)
	if blocked.Level != domain.RiskBlock {
		t.Fatalf("essential package risk = %v", blocked.Level)
	}
	if got := AssessRisk(domain.Package{Name: "systemd", Protected: true}, domain.OpUpgrade); got.Level != domain.RiskBlock {
		t.Fatalf("protected package update risk = %v, want %v", got.Level, domain.RiskBlock)
	}
	warn := AssessRisk(domain.Package{Name: "libc6", Priority: "required"}, domain.OpPurge)
	if warn.Level != domain.RiskWarn || len(warn.Reasons) != 1 {
		t.Fatalf("unexpected warning: %#v", warn)
	}
	if got := AssessRisk(domain.Package{Name: "libc6", Priority: "required"}, domain.OpInstall); got.Level != domain.RiskWarn {
		t.Fatalf("critical package installation should require a warning: %#v", got)
	}
	if got := AssessRisk(domain.Package{Name: "systemd", Essential: true}, domain.OpUpdate); got.Level != domain.RiskNone {
		t.Fatalf("index refresh should not carry package risk: %#v", got)
	}
}
