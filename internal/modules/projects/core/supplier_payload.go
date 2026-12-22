package core

// DecisionPayload è il contenuto dell'evento di storia che registra la decisione del PM con la sua nota.
type DecisionPayload struct {
	Note string `json:"note"`
}

// DeliverablePayload è il contenuto dell'evento di storia che nomina un deliverable.
type DeliverablePayload struct {
	Deliverable string `json:"deliverable"`
}

// DeliveryPayload è il contenuto dell'evento di storia di una consegna, con la nota di chi la decide.
type DeliveryPayload struct {
	Deliverable string `json:"deliverable"`
	Note        string `json:"note"`
}

// PmNotice è la parte comune delle notifiche al PM: l'evento e se il progetto non ha un PM.
type PmNotice struct {
	Event string `json:"event"`
	NoPM  bool   `json:"no_pm,omitempty"`
}

// SetEvent imposta l'evento e se manca il PM; lo usa chi notifica il PM senza conoscere il tipo di avviso.
func (n *PmNotice) SetEvent(event string, noPM bool) {
	n.Event, n.NoPM = event, noPM
}

// ClaimNotice è l'avviso al PM per un SAL del fornitore.
type ClaimNotice struct {
	PmNotice
	WorkPackage string `json:"work_package"`
	Number      int    `json:"number"`
}

// DeliveryNotice è l'avviso al PM per un deliverable del fornitore.
type DeliveryNotice struct {
	PmNotice
	Deliverable string `json:"deliverable"`
}
