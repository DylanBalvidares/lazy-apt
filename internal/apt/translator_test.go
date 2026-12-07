package apt

import (
	"testing"

	"lazy-apt/internal/domain"
)

func TestTranslatorMarksModificationPhases(t *testing.T) {
	cases := []struct {
		line      string
		phase     string
		modifying bool
	}{
		{"Reading package lists...", "Leyendo índices de APT", false},
		{"Setting up curl (8.14.1)", "Configurando paquetes", true},
		{"Unpacking curl (8.14.1)", "Desempaquetando paquetes", true},
		{"Removing curl", "Eliminando paquetes", true},
		{"Processing triggers for man-db", "Procesando triggers", false},
	}
	for _, tc := range cases {
		events := Translator{}.Translate(tc.line)
		found := false
		for _, event := range events {
			if event.Kind == domain.EventPhase && event.Text == tc.phase && event.Modifying == tc.modifying {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: events = %#v, want phase %q", tc.line, events, tc.phase)
		}
	}
}

func TestTranslatorEmitsDeterminedProgress(t *testing.T) {
	events := Translator{}.Translate("Progress: [ 42%]")
	for _, event := range events {
		if event.Kind == domain.EventProgress && event.Determined && event.Progress > 0.4 {
			return
		}
	}
	t.Fatalf("events = %#v", events)
}
