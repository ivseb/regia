package testmgmt

// AcceptancePlanView è il documento di AcceptancePlanDocument. Oltre ai dati
// salvati include i candidati alla firma e lo stato di ciascun ciclo.
type AcceptancePlanView struct {
	Anchor       string                `json:"anchor"`
	Revision     int                   `json:"revision"`
	Days         int                   `json:"days"`
	WarningDays  int                   `json:"warning_days"`
	FinalMember  string                `json:"final_member"`
	FinalBody    string                `json:"final_body"`
	Programs     []AcceptanceProgram   `json:"programs"`
	Members      []Candidate           `json:"members"`
	Bodies       []Candidate           `json:"bodies"`
	Cycles       []Candidate           `json:"cycles"`
	Targets      []AcceptanceTarget    `json:"targets"`
	Requirements []string              `json:"requirements"`
	Uncovered    bool                  `json:"uncovered"`
	Defects      []Candidate           `json:"defects"`
	Conditions   []AcceptanceCondition `json:"conditions"`
}

// AcceptanceProgram include anche i programmi privi di responsabile.
type AcceptanceProgram struct {
	Candidate
	Owner *string `json:"owner"`
}

// Per un ciclo non ancora assegnato Cycle è vuoto e Status vale «missing».
type AcceptanceTarget struct {
	Target
	Status string `json:"status"`
}

// AcceptanceCondition distingue la persona responsabile da chi verifica la chiusura.
type AcceptanceCondition struct {
	Candidate
	Owner     string `json:"owner"`
	Verifier  string `json:"verifier"`
	Due       string `json:"due"`
	Closed    bool   `json:"closed"`
	Rationale string `json:"rationale"`
	Target    string `json:"target"`
}
