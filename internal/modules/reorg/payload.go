package reorg

// Dati scritti nel registro: il nome dei campi è il contratto letto da chi consulta le azioni.

type savedPayload struct {
	Title       string `json:"title"`
	EffectiveOn string `json:"effective_on"`
	Moves       int    `json:"moves"`
}

type scheduledPayload struct {
	EffectiveOn string `json:"effective_on"`
}

type movedPayload struct {
	ParentID *string `json:"parent_id"`
	ReorgID  string  `json:"reorg_id"`
}

type reorgRefPayload struct {
	ReorgID string `json:"reorg_id"`
}

type appliedPayload struct {
	Moves int `json:"moves"`
}

type failedPayload struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}
