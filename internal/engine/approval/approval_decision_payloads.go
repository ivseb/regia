package approval

import "regia/internal/platform/sqlval"

// Contratti JSON di avvisi, storia e registro scritti dalle decisioni: le chiavi e il loro ordine
// sono quelle lette da chi consulta il registro, quindi non si cambiano.

// byAdminNotice avvisa chi avrebbe deciso un passo che l'ha deciso d'ufficio chi amministra.
type byAdminNotice struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
}

// signaturePayload è il registro di una firma intermedia in un passo «devono firmare tutti».
type signaturePayload struct {
	RequestID  string  `json:"request_id"`
	StepID     string  `json:"step_id"`
	Decision   string  `json:"decision"`
	Signature  bool    `json:"signature"`
	Left       int     `json:"left"`
	OnBehalfOf *string `json:"on_behalf_of,omitempty"`
}

// signatureActivity è la riga di storia dell'elemento per una firma intermedia.
type signatureActivity struct {
	Decision   string `json:"decision"`
	Comment    string `json:"comment"`
	Conditions string `json:"conditions"`
	Left       int    `json:"left"`
}

// levelPlace è il livello di chi firma un passo nel registro: unit_id è null se il livello non ha un'unità.
type levelPlace struct {
	Level  string  `json:"level"`
	UnitID *string `json:"unit_id"`
}

func levelRef(lv signerLevel) levelPlace {
	return levelPlace{Level: lv.Level, UnitID: sqlval.OptionalString(lv.UnitID)}
}

// levelChangePayload è il registro della salita di un passo al livello sopra.
type levelChangePayload struct {
	RequestID string     `json:"request_id"`
	ElementID string     `json:"element_id"`
	Role      string     `json:"role"`
	Before    levelPlace `json:"before"`
	After     levelPlace `json:"after"`
}

// recomputePayload è il registro del ricalcolo di chi firma; element_id è null senza elemento.
type recomputePayload struct {
	RequestID string     `json:"request_id"`
	ElementID *string    `json:"element_id"`
	Reason    string     `json:"reason"`
	Before    levelPlace `json:"before"`
	After     levelPlace `json:"after"`
}

// requestedActivity è la riga di storia dell'apertura di una richiesta.
type requestedActivity struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Steps     int    `json:"steps"`
}

// togetherActivity è la decisione scritta quando la richiesta si chiude insieme a un'altra catena.
type togetherActivity struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
	Together bool   `json:"together"`
}

type togetherPayload struct {
	ElementID string `json:"element_id"`
	Stage     string `json:"stage"`
	Note      string `json:"note"`
}

// partialActivity dice chi è stato coperto dall'approvazione del budget e chi deve ancora decidere.
type partialActivity struct {
	RequestID string   `json:"request_id"`
	Comment   string   `json:"comment"`
	Covered   []string `json:"covered"`
	Remaining []string `json:"remaining"`
}

type partialPayload struct {
	ElementID string   `json:"element_id"`
	Stage     string   `json:"stage"`
	Note      string   `json:"note"`
	Covered   []string `json:"covered"`
	Remaining []string `json:"remaining"`
}

// reopenedActivity è la riga di storia di una decisione corretta; to compare solo se la fase è tornata indietro.
type reopenedActivity struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Decision  string `json:"decision"`
	Reason    string `json:"reason"`
	To        string `json:"to,omitempty"`
}

type reopenPayload struct {
	RequestID         string `json:"request_id"`
	ElementID         string `json:"element_id"`
	Decision          string `json:"decision"`
	RequestStatus     string `json:"request_status"`
	Reason            string `json:"reason"`
	BackTo            string `json:"back_to"`
	ConditionsRemoved int64  `json:"conditions_removed"`
}

// withdrawnActivity è la riga di storia di una richiesta ritirata; to compare solo se la fase è tornata indietro.
type withdrawnActivity struct {
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
	To        string `json:"to,omitempty"`
}

type withdrawnNotice struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
}

type withdrawPayload struct {
	ElementID string `json:"element_id"`
	Stage     string `json:"stage"`
	Subject   string `json:"subject"`
	Reason    string `json:"reason"`
	BackTo    string `json:"back_to"`
}

// openPayload è il registro dell'apertura di una richiesta: amount_cents e element_id sono null se mancano,
// subject si scrive solo se la richiesta non è un cancello di fase.
type openPayload struct {
	ElementID   *string `json:"element_id"`
	Stage       string  `json:"stage"`
	AmountCents *int64  `json:"amount_cents"`
	Subject     string  `json:"subject,omitempty"`
}

// decisionPayload è il registro di una decisione su un passo.
type decisionPayload struct {
	RequestID  string  `json:"request_id"`
	StepID     string  `json:"step_id"`
	Decision   string  `json:"decision"`
	Conditions int     `json:"conditions,omitempty"`
	OnBehalfOf *string `json:"on_behalf_of,omitempty"`
	MeetingID  string  `json:"meeting_id,omitempty"`
	ByAdmin    bool    `json:"by_admin,omitempty"`
}

// decisionActivity è la riga di storia di una decisione.
type decisionActivity struct {
	Decision   string `json:"decision"`
	Comment    string `json:"comment"`
	Conditions string `json:"conditions"`
	ByAdmin    bool   `json:"by_admin,omitempty"`
}
