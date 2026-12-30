package admin

import (
	"slices"
	"strings"

	"regia/internal/platform/admin/internal/rolesql"
)

// SuggestedRole è un ruolo proposto per un gruppo: si aggiunge solo se chi amministra lo sceglie.
type SuggestedRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

// groupSuggestions: i ruoli che di solito servono ai gruppi di partenza, riconosciuti dal nome. Un gruppo con un altro
// nome non riceve proposte.
var groupSuggestions = map[string][]string{
	"demand management":   {"editor", "campaign_manager"},
	"pmo":                 {"editor", "portfolio_manager"},
	"architetture":        {"editor", "architect", "assessor"},
	"architecture":        {"editor", "architect", "assessor"},
	"sicurezza":           {"editor", "security_ops", "assessor"},
	"security":            {"editor", "security_ops", "assessor"},
	"privacy (dpo)":       {"viewer", "dpo", "assessor"},
	"compliance":          {"viewer", "compliance_officer", "assessor"},
	"incident management": {"editor", "incident_manager"},
	"risk management":     {"viewer", "risk_manager"},
}

// suggestedRoles restituisce le proposte che il gruppo non ha ancora, tra i ruoli dell'organizzazione.
func suggestedRoles(group string, held []Holder, roles []rolesql.OrganizationRolesRow) []SuggestedRole {
	out := []SuggestedRole{}
	for _, key := range groupSuggestions[strings.ToLower(strings.TrimSpace(group))] {
		i := slices.IndexFunc(roles, func(r rolesql.OrganizationRolesRow) bool { return r.Key == key })
		if i < 0 || slices.ContainsFunc(held, func(h Holder) bool { return h.ID == roles[i].ID }) {
			continue
		}
		out = append(out, SuggestedRole{ID: roles[i].ID, Name: roles[i].Name, Key: key})
	}
	return out
}
