package sendback

// Contenuti della storia, del registro e delle notifiche: stesse chiavi di sempre, tipi fissi.

type returnActivity struct {
	ReturnID string `json:"return_id"`
	Project  string `json:"project"`
	Reason   string `json:"reason"`
}

type returnProjectActivity struct {
	ReturnID string `json:"return_id"`
	Request  string `json:"request"`
	Reason   string `json:"reason"`
}

type returnAudit struct {
	ReturnID     string `json:"return_id"`
	ProjectID    string `json:"project_id"`
	From         string `json:"from"`
	To           string `json:"to"`
	Alternatives int    `json:"alternatives"`
}

// decisionPayload serve sia alla storia sia al registro della decisione del business.
type decisionPayload struct {
	ReturnID string `json:"return_id"`
	Decision string `json:"decision"`
	Note     string `json:"note"`
	ByAdmin  bool   `json:"by_admin,omitempty"`
}

type closedActivity struct {
	Reason        string `json:"reason"`
	ReturnedCents int64  `json:"returned_cents"`
}

type closeAudit struct {
	Reason      string `json:"reason"`
	ReturnCents int64  `json:"return_cents"`
	BatchID     string `json:"batch_id"`
}

type settingsAudit struct {
	ReturnPhase string `json:"return_phase"`
}

type closesAudit struct {
	BusinessCloses bool `json:"business_closes"`
}

type daysNotice struct {
	Event string `json:"event"`
	Days  int    `json:"days"`
	Note  string `json:"note,omitempty"`
}

type closeNotice struct {
	Event string `json:"event"`
	Note  string `json:"note,omitempty"`
}

type phaseNotice struct {
	From       string `json:"from"`
	To         string `json:"to"`
	ToCategory string `json:"to_category"`
	Return     bool   `json:"return"`
}
