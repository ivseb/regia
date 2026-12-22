package core

import (
	"slices"
)

// Problem è un errore o un avviso nella definizione di un processo. Path indica il
// punto (es. "transitions[3].to") per l'editor.
type Problem struct {
	Level string `json:"level"` // error | warning
	Path  string `json:"path"`
	Msg   string `json:"message"`
	// Code è il code specifico (validation.rule.xxx) per gli errori delle regole: il client lo traduce.
	Code string `json:"code,omitempty"`
}

// HasErrors dice se ci sono errori bloccanti.
func HasErrors(ps []Problem) bool {
	return slices.ContainsFunc(ps, func(p Problem) bool { return p.Level == "error" })
}
