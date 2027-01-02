package reviews

// Contenuto delle voci di storia, degli avvisi e delle righe del registro che le valutazioni scrivono.

// reviewHead sono i dati che ogni voce di storia di una valutazione porta con sé.
type reviewHead struct {
	Review string `json:"review"`
	Type   string `json:"type"`
	Team   string `json:"team"`
}

func (r *reviewRow) head() reviewHead {
	return reviewHead{Review: r.Key, Type: r.TypeName, Team: r.Team}
}

// decidedEvent: l'esito è stato deciso.
type decidedEvent struct {
	reviewHead
	Outcome       string `json:"outcome"`
	Polarity      string `json:"polarity"`
	Prescriptions int    `json:"prescriptions"`
	// ByAnswers: non l'ha deciso nessuno, è quello calcolato dalle risposte.
	ByAnswers bool `json:"by_answers,omitempty"`
}

// answersToTeamEvent: la valutazione doveva chiudersi da sola, e invece la esamina il team; Why è il codice del motivo.
type answersToTeamEvent struct {
	reviewHead
	Why string `json:"why"`
}

// disputeOpenedEvent: qualcuno non è d'accordo con l'esito.
type disputeOpenedEvent struct {
	reviewHead
	Note    string `json:"note"`
	Who     string `json:"who"`
	Outcome string `json:"outcome"`
}

// disputeDecidedEvent: il livello sopra ha confermato o cambiato l'esito (Previous solo se cambiato).
type disputeDecidedEvent struct {
	reviewHead
	Decision string `json:"decision"`
	Outcome  string `json:"outcome"`
	Note     string `json:"note"`
	Previous string `json:"previous,omitempty"`
}

// reviewNotice è l'avviso di una valutazione; Outcome compare solo dove l'esito è il tema dell'avviso
// (un puntatore, perché un esito vuoto resta una chiave presente).
type reviewNotice struct {
	Event   string  `json:"event"`
	Team    string  `json:"team"`
	Outcome *string `json:"outcome,omitempty"`
}

// openedNotice avvisa che la valutazione è stata aperta.
type openedNotice struct {
	Event string `json:"event"`
	Team  string `json:"team"`
	Type  string `json:"type"`
}

// sectionNotice avvisa chi compila che gli è stata assegnata una sezione.
type sectionNotice struct {
	Event   string `json:"event"`
	Section string `json:"section"`
	Team    string `json:"team"`
}

// decideAudit è la riga del registro per l'esito deciso; Proposed e Overridden ci sono solo se il
// questionario a punteggio ne aveva proposto uno.
type decideAudit struct {
	Outcome       string `json:"outcome"`
	Prescriptions int    `json:"prescriptions"`
	ByAdmin       bool   `json:"by_admin"`
	Proposed      string `json:"proposed,omitempty"`
	Overridden    *bool  `json:"overridden,omitempty"`
}

// answersAudit è la riga del registro per la valutazione che si è chiusa da sola; Proposed è l'esito calcolato dal
// punteggio, diverso da Outcome quando le risposte hanno portato anche delle prescrizioni.
type answersAudit struct {
	Outcome       string  `json:"outcome"`
	Proposed      string  `json:"proposed"`
	Percent       float64 `json:"percent"`
	Prescriptions int     `json:"prescriptions"`
}

// revisitData e revisitCleared sono il contenuto della storia e del registro per «da rivedere».
type revisitData struct {
	Data []string `json:"data"`
}

type revisitCleared struct {
	Note string   `json:"note"`
	Data []string `json:"data"`
}
