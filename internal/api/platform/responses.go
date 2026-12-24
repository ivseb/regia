package platform

import (
	adminhttp "regia/internal/api/admin"
	"regia/internal/platform/tenant"
)

// Le risposte di forma fissa dei gestori della piattaforma; i campi seguono l'ordine alfabetico
// delle chiavi JSON, come le mappe che hanno sostituito.

// itemsOut è l'elenco delle organizzazioni e di quelle eliminate; una lista nulla resta `null`.
type itemsOut struct {
	Deleted []tenant.Deletion `json:"deleted"`
	Items   []tenant.Summary  `json:"items"`
}

// renamedOut è la risposta al cambio di nome.
type renamedOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// statusOut è la risposta alla sospensione o riattivazione.
type statusOut struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// inviteOut è l'esito dell'invito al primo amministratore; il collegamento può mancare (`null`).
type inviteOut struct {
	Email   string              `json:"email"`
	Emailed bool                `json:"emailed"`
	Link    *adminhttp.LinkJSON `json:"link"`
}

// createdOut è la risposta alla creazione di un'organizzazione: invite e invite_error
// compaiono solo quando c'è stato un invito.
type createdOut struct {
	Invite      *inviteOut `json:"invite,omitempty"`
	InviteError bool       `json:"invite_error,omitempty"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	TenantID    string     `json:"tenant_id"`
}
