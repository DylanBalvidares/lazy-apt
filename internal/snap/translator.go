package snap

import (
	"regexp"
	"strconv"
	"strings"

	"lazy-apt/internal/domain"
)

var percentPattern = regexp.MustCompile(`(\d+)%`)

// Translator maps snapd progress output to common events.
type Translator struct{}

func (Translator) Translate(line string) []domain.Event {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil
	}
	var events []domain.Event
	if match := percentPattern.FindStringSubmatch(trimmed); match != nil {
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
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "download snap"):
		phase = "Descargando snap"
	case strings.Contains(lower, "fetch and check assertions"):
		phase = "Verificando aserciones"
	case strings.Contains(lower, "mount snap") || strings.Contains(lower, "copy snap"):
		phase, modifying = "Preparando snap", true
	case strings.Contains(lower, "install snap"):
		phase, modifying = "Instalando snap", true
	case strings.Contains(lower, "setup snap"):
		phase, modifying = "Configurando snap", true
	case strings.Contains(lower, "refresh snap"):
		phase, modifying = "Actualizando snap", true
	case strings.Contains(lower, "remove snap"):
		phase, modifying = "Eliminando snap", true
	case strings.Contains(lower, "stop snap") || strings.Contains(lower, "start snap"):
		phase = "Servicios del snap"
	}
	if phase != "" {
		events = append(events, domain.Event{Kind: domain.EventPhase, Text: phase, Modifying: modifying})
	}
	return events
}
