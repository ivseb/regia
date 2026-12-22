package element

import (
	"regexp"
)

// Tipi di destinatario.
const (
	OrgToGroup  = "group"  // un gruppo (anche i sottogruppi, come sempre)
	OrgToMember = "member" // una persona
	OrgToRole   = "role"   // chi ha quel ruolo (stakeholder) sulla richiesta, persona o gruppo
	OrgToBody   = "body"   // i membri votanti di un organo di governo
)

// OrgRecipient è un destinatario: id per gruppo, persona e organo, key per il ruolo. Name si
// compila solo in uscita, per mostrarlo.
type OrgRecipient struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
}

// ---------------------------------------------------------------------------------------------
// Scrittura.

// ReUUID riconosce un identificativo, in maiuscolo o minuscolo.
var ReUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
