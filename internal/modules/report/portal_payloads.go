package report

// Contenuti di notifiche, storia e registro scritti dal portale: sono struct per fissare le chiavi JSON.

// referentNotice è il payload degli avvisi fra richiedente e chi segue la richiesta: l'evento e il testo citato
// (presente anche se vuoto).
type referentNotice struct {
	Event string `json:"event"`
	Quote string `json:"quote"`
}

// eventNotice è un avviso senza testo obbligatorio (il sollecito, la correzione): il messaggio si omette se manca.
type eventNotice struct {
	Event string `json:"event"`
	Quote string `json:"quote,omitempty"`
}

// nudgeAudit: a chi è andato il sollecito e se c'era un messaggio.
type nudgeAudit struct {
	To   []string `json:"to"`
	Note bool     `json:"note"`
}

// closeAnswerAudit è l'esito della richiesta di chiusura (closed o declined).
type closeAnswerAudit struct {
	Answer string `json:"answer"`
}

// recipientsAudit: a chi è andato l'avviso.
type recipientsAudit struct {
	To []string `json:"to"`
}

// attachmentAdded è la riga della storia per un allegato aggiunto.
type attachmentAdded struct {
	AttachmentID string `json:"attachment_id"`
	Name         string `json:"name"`
}

// attachmentAudit è la traccia di registro di un allegato nato da un file della bozza.
type attachmentAudit struct {
	ElementID string `json:"element_id"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Mime      string `json:"mime"`
	From      string `json:"from"`
}

// routingRule è la riga della storia per una regola del portale (instradamento o sponsor) applicata alla richiesta.
type routingRule struct {
	Rule   string `json:"rule"`
	Action string `json:"action"`
	Note   string `json:"note"`
}

// entryAudit è la traccia di registro di una modifica a una voce del catalogo.
type entryAudit struct {
	Entry string `json:"entry"`
}

// commentBody è il corpo di un commento senza menzioni (il portale non ne scrive).
type commentBody struct {
	Format   string `json:"format"`
	Mentions []any  `json:"mentions"`
}

// commentAdded è la riga della storia per un commento aggiunto.
type commentAdded struct {
	CommentID string `json:"comment_id"`
}

// portalSettingsAudit è la traccia di registro del salvataggio della configurazione del portale.
type portalSettingsAudit struct {
	Types int `json:"types"`
}
