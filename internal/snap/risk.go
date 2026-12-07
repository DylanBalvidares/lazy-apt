package snap

import (
	"strings"

	"lazy-apt/internal/domain"
)

var systemSnaps = map[string]bool{
	"snapd": true,
	"bare":  true,
	"core":  true,
}

var systemPrefixes = []string{"core", "gnome-", "gtk-", "kde-"}

// isSystemSnap blocks base and system snaps, whose removal breaks other snaps.
func isSystemSnap(pkg domain.Package) bool {
	if systemSnaps[pkg.Name] {
		return true
	}
	for _, prefix := range systemPrefixes {
		if strings.HasPrefix(pkg.Name, prefix) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(pkg.DetailValue("notas")), "base")
}

func assessRisk(pkg domain.Package, op domain.Operation) domain.Risk {
	if op == domain.OpRefresh {
		return domain.Risk{Level: domain.RiskNone}
	}
	if isSystemSnap(pkg) {
		return domain.Risk{
			Level:   domain.RiskBlock,
			Reasons: []string{"snap base o del sistema: operación bloqueada"},
		}
	}
	risk := domain.Risk{Level: domain.RiskNone}
	notes := strings.ToLower(pkg.DetailValue("notas"))
	if strings.Contains(notes, "classic") {
		risk.Level = domain.RiskWarn
		risk.AddReason("confinamiento clásico: el snap accede a recursos fuera de su sandbox")
	}
	if strings.Contains(notes, "disabled") {
		risk.Level = domain.RiskWarn
		risk.AddReason("el snap está deshabilitado")
	}
	if op == domain.OpPurge {
		risk.Level = domain.RiskWarn
		risk.AddReason("eliminar sin snapshot borrará los datos guardados del snap")
	}
	return risk
}

func riskFlags(pkg domain.Package) []string {
	var flags []string
	if isSystemSnap(pkg) {
		flags = append(flags, "Snap base o del sistema")
	}
	notes := strings.ToLower(pkg.DetailValue("notas"))
	if strings.Contains(notes, "classic") {
		flags = append(flags, "Confinamiento clásico")
	}
	if strings.Contains(notes, "disabled") {
		flags = append(flags, "Deshabilitado")
	}
	return flags
}

func capabilities() []domain.Operation {
	return []domain.Operation{domain.OpUpgrade, domain.OpRemove, domain.OpPurge}
}
