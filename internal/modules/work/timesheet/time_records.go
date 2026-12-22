package timesheet

// Contenuti tipizzati di storia, registro e notifiche delle ore. Le chiavi sono quelle
// lette dall'interfaccia e dai report: non si rinominano.

// timeActivity è la voce di storia di una registrazione rapida.
type timeActivity struct {
	Minutes int    `json:"minutes"`
	Date    string `json:"date"`
}

// cellActivity è la voce di storia di una cella del timesheet.
type cellActivity struct {
	Minutes   int    `json:"minutes"`
	Date      string `json:"date"`
	Timesheet bool   `json:"timesheet"`
}

// cellPrevious è il valore precedente della cella nella voce di storia.
type cellPrevious struct {
	Minutes int `json:"minutes"`
}

// removedLogActivity identifica la registrazione tolta dalla storia dell'elemento.
type removedLogActivity struct {
	ID string `json:"id"`
}

// logAudit è il registro della creazione di una registrazione di ore.
type logAudit struct {
	ElementID string `json:"element_id"`
	MemberID  string `json:"member_id"`
	Minutes   int    `json:"minutes"`
	Source    string `json:"source"`
}

// elementAudit riporta l'elemento di una registrazione cancellata.
type elementAudit struct {
	ElementID string `json:"element_id"`
}

// timeSettingsAudit è il registro del salvataggio delle regole del tempo.
type timeSettingsAudit struct {
	RequireApproval bool    `json:"require_approval"`
	ApproverMode    string  `json:"approver_mode"`
	LockedUntil     *string `json:"locked_until"`
}

// cellsAudit conta le celle cambiate in un salvataggio del timesheet.
type cellsAudit struct {
	Cells int `json:"cells"`
}

// weekAudit riporta la settimana di un invio o di un ritiro.
type weekAudit struct {
	Week string `json:"week"`
}

// submitAudit è il registro dell'invio di una settimana.
type submitAudit struct {
	Week              string `json:"week"`
	Minutes           int64  `json:"minutes"`
	ApprovalRequestID string `json:"approval_request_id"`
}

// decisionAudit è il registro dell'esito di una settimana.
type decisionAudit struct {
	Week    string `json:"week"`
	Comment string `json:"comment"`
}

// reopenAudit è il registro della riapertura di una settimana: motivo e richiesta compaiono solo se ci sono.
type reopenAudit struct {
	Week    string  `json:"week"`
	Reason  string  `json:"reason,omitempty"`
	Request *string `json:"request,omitempty"`
}

// correctionAudit è il registro della richiesta di correzione.
type correctionAudit struct {
	Week     string `json:"week"`
	Reason   string `json:"reason"`
	Notified int    `json:"notified"`
}

// correctionDeclinedAudit è il registro del rifiuto di una correzione.
type correctionDeclinedAudit struct {
	Week    string `json:"week"`
	Reason  string `json:"reason"`
	Request string `json:"request"`
}

// correctionNotice è il contenuto della notifica di richiesta di correzione.
type correctionNotice struct {
	Event    string `json:"event"`
	MemberID string `json:"member_id"`
	Member   string `json:"member"`
	Week     string `json:"week"`
	Comment  string `json:"comment"`
}
