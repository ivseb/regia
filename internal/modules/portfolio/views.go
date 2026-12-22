package portfolio

// Dati scritti nel registro dalle azioni del portafoglio: i nomi dei campi sono il contratto letto
// da chi consulta le azioni.

type valueDecidedPayload struct {
	Checkpoint int    `json:"checkpoint"`
	RequestID  string `json:"request_id"`
	Outcome    string `json:"outcome"`
}

type scenarioSavedPayload struct {
	Name        string `json:"name"`
	Cut         int    `json:"cut"`
	BudgetCents *int64 `json:"budget_cents"`
}

type settingsPayload struct {
	BudgetCents    *int64   `json:"budget_cents"`
	EstimateBasis  string   `json:"estimate_basis"`
	ExcludedPhases []string `json:"excluded_phases"`
	MandatoryFirst bool     `json:"mandatory_first"`
	RankRoles      []string `json:"rank_roles"`
}

type rankPayload struct {
	From         int  `json:"from"`
	Manual       bool `json:"manual"`
	ReasonLength int  `json:"reason_length"`
	To           int  `json:"to"`
}

// rankAdded e rankRemoved sono i due lati della voce «rank» nella storia della richiesta.
type rankAdded struct {
	Position int    `json:"position"`
	Reason   string `json:"reason"`
}

type rankRemoved struct {
	Position int `json:"position"`
}

type scorecardDraftPayload struct {
	Criteria int    `json:"criteria"`
	Key      string `json:"key"`
}

type scorecardKeyPayload struct {
	Key string `json:"key"`
}

type scorecardPublishPayload struct {
	Key     string `json:"key"`
	Version int    `json:"version"`
}

type scoreAdded struct {
	Comment string  `json:"comment"`
	Total   float64 `json:"total"`
	Version int     `json:"version"`
}

type scoreRemoved struct {
	Total float64 `json:"total"`
}

type scorePayload struct {
	ResultID    string  `json:"result_id"`
	ScorecardID string  `json:"scorecard_id"`
	Total       float64 `json:"total"`
	Version     int     `json:"version"`
}
