package responsibilities

// OrganizationView è la fotografia restituita da Organization anche dopo
// una modifica. Pending conta tutti i riesami, Reviews ne riporta fino a cento.
type OrganizationView struct {
	Rules    RuleSettings     `json:"rules"`
	Revision int              `json:"revision"`
	TOM      bool             `json:"tom"`
	Reviews  []AdminReview    `json:"reviews"`
	Pending  int64            `json:"pending"`
	Groups   []GroupCoverage  `json:"groups"`
	Bodies   []BodyCoverage   `json:"bodies"`
	Named    []NamedSigner    `json:"named"`
	Offices  []OfficeCoverage `json:"offices"`
}

// RuleSettings distingue una regola disattivata da una non ancora salvata.
// Senza configurazione Organization restituisce un oggetto vuoto.
type RuleSettings struct {
	Mandates           *bool `json:"mandates,omitempty"`
	Coverage           *bool `json:"coverage,omitempty"`
	IndependentReviews *bool `json:"independent_reviews,omitempty"`
	ControlledDocs     *bool `json:"controlled_docs,omitempty"`
	IndependentBIA     *bool `json:"independent_bia,omitempty"`
	Benefits           *bool `json:"benefits,omitempty"`
	ConfigReason       *bool `json:"config_reason,omitempty"`
}

// AdminReview distingue le azioni amministrative proprie da quelle altrui anche in assenza di un riferimento.
type AdminReview struct {
	ID     string  `json:"id"`
	Action string  `json:"action"`
	Actor  string  `json:"actor"`
	Mine   bool    `json:"mine"`
	Reason string  `json:"reason"`
	At     string  `json:"at"`
	Ref    *string `json:"ref"`
}

// GroupCoverage affianca il numero di persone agli utilizzi del gruppo nelle regole.
type GroupCoverage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int    `json:"size"`
	Uses int64  `json:"uses"`
}

// BodyCoverage confronta la dimensione dell’organo con il quorum e segnala le partecipazioni condivise.
type BodyCoverage struct {
	Name   string   `json:"name"`
	Size   int      `json:"size"`
	Quorum int      `json:"quorum"`
	Shared []string `json:"shared"`
}

// NamedSigner indica se il firmatario è attivo e chi può sostituirlo.
type NamedSigner struct {
	Name    string   `json:"name"`
	Person  string   `json:"person"`
	Active  bool     `json:"active"`
	Backups []string `json:"backups"`
}

// OfficeCoverage conta le persone disponibili per uno specifico incarico in un’area.
type OfficeCoverage struct {
	Area string `json:"area"`
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Size int    `json:"size"`
}
