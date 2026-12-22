package process

import (
	"slices"
	"strings"

	"regia/internal/engine/core"
)

// ResumeRoles sono i ruoli dei passaggi (non di sistema) che portano nella fase: chi può ritirare può riprendere.
func ResumeRoles(w *core.Workflow, phase string) []string {
	out := []string{}
	for _, t := range w.Transitions {
		if t.System || !strings.EqualFold(t.To, phase) {
			continue
		}
		if len(t.Roles) == 0 {
			return []string{} // c'è un passaggio aperto a tutti: lo è anche «Riprendi»
		}
		for _, r := range t.Roles {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// FindPhase cerca per nome una fase del processo.
func FindPhase(w *core.Workflow, name string) (core.Phase, bool) {
	for _, p := range w.Phases {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return core.Phase{}, false
}
