package flatpak

import (
	"regexp"
	"strconv"
	"strings"

	"lazy-apt/internal/domain"
)

var percentPattern = regexp.MustCompile(`(\d+)%`)

// Translator maps flatpak output to common events.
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
	case strings.Contains(lower, "looking for updates"):
		phase = "Buscando actualizaciones"
	case strings.Contains(lower, "updating appstream") || strings.Contains(lower, "appstream"):
		phase = "Actualizando metadatos"
	case strings.Contains(lower, "installing"):
		phase, modifying = "Instalando", true
	case strings.Contains(lower, "updating"):
		phase, modifying = "Actualizando", true
	case strings.Contains(lower, "uninstalling"):
		phase, modifying = "Desinstalando", true
	case strings.Contains(lower, "deleting data"):
		phase, modifying = "Borrando datos", true
	case strings.Contains(lower, "pruning"):
		phase = "Limpiando"
	}
	if phase != "" {
		events = append(events, domain.Event{Kind: domain.EventPhase, Text: phase, Modifying: modifying})
	}
	return events
}
