package flatpak

import (
	"strings"

	"lazy-apt/internal/domain"
)

func isRuntime(pkg domain.Package) bool {
	return strings.HasPrefix(pkg.ID, "runtime/")
}

func isRunning(pkg domain.Package) bool {
	return pkg.DetailValue("en_ejecucion") == "sí"
}

func assessRisk(pkg domain.Package, op domain.Operation) domain.Risk {
	if op == domain.OpRefresh {
		return domain.Risk{Level: domain.RiskNone}
	}
	risk := domain.Risk{Level: domain.RiskNone}
	if isRuntime(pkg) && (op == domain.OpRemove || op == domain.OpPurge) {
		risk.Level = domain.RiskWarn
		risk.AddReason("runtime compartido: otras aplicaciones pueden depender de él")
	}
	if isRunning(pkg) {
		risk.Level = domain.RiskWarn
		risk.AddReason("la aplicación está en ejecución; ciérrala antes de continuar")
	}
	if op == domain.OpPurge {
		risk.Level = domain.RiskWarn
		risk.AddReason("se borrarán también los datos de la aplicación")
	}
	return risk
}

func riskFlags(pkg domain.Package) []string {
	var flags []string
	if isRuntime(pkg) {
		flags = append(flags, "Runtime compartido")
	}
	if isRunning(pkg) {
		flags = append(flags, "En ejecución")
	}
	return flags
}

func capabilities() []domain.Operation {
	return []domain.Operation{domain.OpUpgrade, domain.OpRemove, domain.OpPurge, domain.OpRefresh}
}
