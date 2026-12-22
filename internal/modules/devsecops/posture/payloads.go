package posture

// shortenedAudit è la traccia di una deroga accettata per meno tempo di quello chiesto.
type shortenedAudit struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// askAudit è la traccia di una domanda, di un sollecito o di una risposta.
type askAudit struct {
	Kind        string `json:"kind"`
	Application string `json:"application"`
	Reminder    bool   `json:"reminder,omitempty"`
	Deployment  string `json:"deployment,omitempty"`
	Exception   string `json:"exception,omitempty"`
}

// askNotice è l'avviso di una domanda o di una risposta.
type askNotice struct {
	Event string `json:"event"`
	Ask   string `json:"ask"`
}
