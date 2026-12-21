package elements

import (
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/knowledge"
)

// searchPage è la pagina di risultati della ricerca, con ciò che l'elenco aggiunge su richiesta.
type searchPage struct {
	Review    []string                         `json:"review,omitempty"`
	Documents map[string]knowledge.PageVersion `json:"documents,omitempty"`
	engine.Page
	// Demand: colonne della domanda per le richieste della pagina (solo con demand=1).
	Demand map[string]demand.Column `json:"demand,omitempty"`
}

// updateElementRequest è il corpo della modifica di un elemento.
type updateElementRequest struct {
	Version  int     `json:"version"`
	Title    *string `json:"title"`
	BodyText *string `json:"body_text"`
	// Fields: i campi personalizzati dipendono dal tipo (definiti dall'organizzazione): chiavi e tipi non sono noti.
	Fields map[string]any `json:"fields"`
	// Ask: se la modifica cambia il processo o la fase, o chiude valutazioni e documenti, non salvarla e dillo
	// (409 element.confirm_change, con gli effetti). Chi conferma rimanda la stessa modifica senza ask.
	Ask bool `json:"ask"`
}

// transitionRequest è il corpo del cambio di fase.
type transitionRequest struct {
	To      string `json:"to"`
	Comment string `json:"comment"`
	// Override: chi amministra scavalca d'ufficio i controlli non superati, con la motivazione in comment.
	Override bool `json:"override"`
}

// historyResponse è la risposta della storia di un elemento.
type historyResponse struct {
	Items []engine.Activity `json:"items"`
}

// confidentialRequest è il corpo che rende riservata una richiesta e dice chi la vede.
type confidentialRequest struct {
	On      bool     `json:"on"`
	Members []string `json:"members"`
	Groups  []string `json:"groups"`
}

// addLinkRequest è il corpo che collega l'elemento a un altro.
type addLinkRequest struct {
	Type      string `json:"type"`
	Direction string `json:"direction"` // out | in
	Target    string `json:"target"`    // chiave o id
}

// setStakeholderRequest è il corpo che assegna un ruolo a una persona o a un gruppo.
type setStakeholderRequest struct {
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
	// Replace: sostituisce chi ha il ruolo (per i ruoli a titolare unico vale sempre).
	Replace bool `json:"replace"`
	// Reason: perché si cambia il ruolo; obbligatoria se qualcuno lo perde.
	Reason string `json:"reason"`
}

// removeStakeholderRequest è il corpo opzionale che toglie un ruolo, con la motivazione.
type removeStakeholderRequest struct {
	Reason string `json:"reason"`
}

// deleteElementAudit è il contenuto del registro per un elemento eliminato.
type deleteElementAudit struct {
	Key              string `json:"key"`
	Title            string `json:"title"`
	RelationsRemoved int64  `json:"relations_removed"`
}

// stakeholderAddAudit è il contenuto del registro per un ruolo assegnato.
type stakeholderAddAudit struct {
	Key      string `json:"key"`
	Role     string `json:"role"`
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
	Replace  bool   `json:"replace"`
	Reason   string `json:"reason,omitempty"`
}

// stakeholderRemoveAudit è il contenuto del registro per un ruolo tolto.
type stakeholderRemoveAudit struct {
	Key      string `json:"key"`
	Role     string `json:"role"`
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
	Reason   string `json:"reason"`
}
