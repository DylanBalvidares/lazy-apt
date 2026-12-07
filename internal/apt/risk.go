package apt

import (
	"strings"

	"lazy-apt/internal/domain"
)

// assessRisk applies the APT policy: Essential/Protected packages are blocked,
// required/important priorities need a reinforced confirmation.
func assessRisk(pkg domain.Package, op domain.Operation) domain.Risk {
	if op == domain.OpRefresh {
		return domain.Risk{Level: domain.RiskNone}
	}
	flags := make([]string, 0, 2)
	if pkg.DetailValue("essential") == "sí" {
		flags = append(flags, "Essential")
	}
	if pkg.DetailValue("protected") == "sí" {
		flags = append(flags, "Protected")
	}
	if len(flags) > 0 {
		return domain.Risk{
			Level:   domain.RiskBlock,
			Reasons: []string{strings.Join(flags, " y ") + ": operación bloqueada"},
		}
	}
	if priority := pkg.DetailValue("prioridad"); priority == "required" || priority == "important" {
		return domain.Risk{
			Level:   domain.RiskWarn,
			Reasons: []string{"prioridad " + priority + "; escribe el nombre para confirmar"},
		}
	}
	return domain.Risk{Level: domain.RiskNone}
}

func riskFlags(pkg domain.Package) []string {
	var flags []string
	if pkg.DetailValue("essential") == "sí" {
		flags = append(flags, "Essential")
	}
	if pkg.DetailValue("protected") == "sí" {
		flags = append(flags, "Protected")
	}
	if priority := pkg.DetailValue("prioridad"); priority == "required" || priority == "important" {
		flags = append(flags, "Prioridad "+priority)
	}
	return flags
}
