package service

import (
	"fmt"
	"strings"

	"lazy-apt/internal/domain"
)

type Risk struct {
	Level   domain.RiskLevel
	Reasons []string
}

func AssessRisk(pkg domain.Package, operation domain.Operation) Risk {
	if operation == domain.OpUpdate {
		return Risk{Level: domain.RiskNone}
	}
	if pkg.Essential || pkg.Protected {
		flags := make([]string, 0, 2)
		if pkg.Essential {
			flags = append(flags, "Essential")
		}
		if pkg.Protected {
			flags = append(flags, "Protected")
		}
		return Risk{Level: domain.RiskBlock, Reasons: []string{strings.Join(flags, " y ") + ": operación bloqueada"}}
	}
	reasons := make([]string, 0, 1)
	if pkg.Priority == "required" || pkg.Priority == "important" {
		reasons = append(reasons, fmt.Sprintf("prioridad %s; escribe %q para confirmar", pkg.Priority, pkg.Name))
	}
	if len(reasons) > 0 {
		return Risk{Level: domain.RiskWarn, Reasons: reasons}
	}
	return Risk{Level: domain.RiskNone}
}
