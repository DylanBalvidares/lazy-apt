package apt

import (
	"regexp"
	"strconv"
	"strings"

	"lazy-apt/internal/domain"
)

var progressPattern = regexp.MustCompile(`\[\s*(\d+)%\]`)

// Translator maps apt-get output to phases, progress and the point of no return.
type Translator struct{}

func (Translator) Translate(line string) []domain.Event {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil
	}
	var events []domain.Event

	if match := progressPattern.FindStringSubmatch(trimmed); match != nil {
		if percent, err := strconv.Atoi(match[1]); err == nil {
			events = append(events, domain.Event{
				Kind:       domain.EventProgress,
				Progress:   float64(percent) / 100,
				Determined: true,
			})
		}
	}

	phase := ""
	modifying := false
	switch {
	case strings.HasPrefix(trimmed, "Unpacking "):
		phase, modifying = "Desempaquetando paquetes", true
	case strings.HasPrefix(trimmed, "Setting up "):
		phase, modifying = "Configurando paquetes", true
	case strings.HasPrefix(trimmed, "Removing "):
		phase, modifying = "Eliminando paquetes", true
	case strings.HasPrefix(trimmed, "Purging "):
		phase, modifying = "Purgando paquetes", true
	case strings.HasPrefix(trimmed, "Preparing to unpack"):
		phase, modifying = "Preparando desempaquetado", true
	case strings.HasPrefix(trimmed, "Processing triggers"):
		phase = "Procesando triggers"
	case strings.HasPrefix(trimmed, "Get:") || strings.HasPrefix(trimmed, "Fetched"):
		phase = "Descargando paquetes"
	case strings.HasPrefix(trimmed, "Reading package lists") || strings.HasPrefix(trimmed, "Building dependency tree"):
		phase = "Leyendo índices de APT"
	case strings.HasPrefix(trimmed, "(Reading database"):
		phase = "Leyendo base de datos de dpkg"
	case strings.HasPrefix(trimmed, "Reading state information"):
		phase = "Analizando dependencias"
	case strings.HasPrefix(trimmed, "Calculating upgrade") || strings.HasPrefix(trimmed, "The following"):
		phase = "Calculando cambios"
	}
	if phase != "" {
		events = append(events, domain.Event{Kind: domain.EventPhase, Text: phase, Modifying: modifying})
	}
	return events
}
