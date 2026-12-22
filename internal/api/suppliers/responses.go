package suppliers

import (
	"time"

	"regia/internal/modules/suppliers"
)

// itemsResponse è la risposta che avvolge un elenco nella chiave «items».
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// supplierDetail è la scheda del fornitore con le sue persone e i suoi affidamenti.
type supplierDetail struct {
	Supplier    suppliers.Row          `json:"supplier"`
	People      []suppliers.Person     `json:"people"`
	Assignments []suppliers.Assignment `json:"assignments"`
}

// memberAdded è la risposta all'invito di una persona del fornitore. Il collegamento
// lo compone il gestore dell'amministrazione (contenuto libero) e manca se non c'è.
type memberAdded struct {
	MemberID   string `json:"member_id"`
	NewAccount bool   `json:"new_account"`
	Link       any    `json:"link"`
	Emailed    bool   `json:"emailed"`
}

// assignmentsResponse sono gli affidamenti con l'indicazione se chi legge può gestirli.
type assignmentsResponse struct {
	Items     []supplierAssignment `json:"items"`
	CanManage bool                 `json:"can_manage"`
}

// portalHome è la pagina iniziale del portale: il fornitore della persona e le sue applicazioni.
type portalHome struct {
	Supplier     *string               `json:"supplier"`
	Applications []suppliers.PortalApp `json:"applications"`
}

// securityWorkView è la scheda degli incarichi di un collaudo, con le scelte per conferirne uno.
type securityWorkView struct {
	Items   []internalWork `json:"items"`
	People  []workOption   `json:"people"`
	Changes []workOption   `json:"changes"`
}

// externalWorkView sono gli incarichi del fornitore con l'ora del server per mostrare le scadenze.
type externalWorkView struct {
	Items []suppliers.WorkItem `json:"items"`
	Now   time.Time            `json:"now"`
}

// createdID è la risposta alla creazione di un incarico.
type createdID struct {
	ID string `json:"id"`
}

// Dati registrati nel registro degli eventi.
type supplierCreateAudit struct {
	Name string `json:"name"`
}

// supplierUpdateAudit riporta solo ciò che la modifica ha toccato; l'archiviazione è presente anche quando vale falso.
type supplierUpdateAudit struct {
	Name     string `json:"name,omitempty"`
	Note     bool   `json:"note,omitempty"`
	Archived *bool  `json:"archived,omitempty"`
}

type supplierAssignAudit struct {
	Assignment  string `json:"assignment"`
	Application string `json:"application"`
	StartsOn    string `json:"starts_on"`
	EndsOn      string `json:"ends_on"`
}

type supplierRevokeAudit struct {
	Assignment  string `json:"assignment"`
	Application string `json:"application"`
}

type workAssignmentAudit struct {
	AssignmentID string `json:"assignment_id"`
}
