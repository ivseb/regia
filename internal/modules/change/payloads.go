package change

// Contenuti del registro e della storia dei change: chiavi e tipi sono il contratto verso chi
// legge la cronologia.

type releaseOrigin struct {
	Service     string `json:"service"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
}

type itemsAudit struct {
	Items int `json:"items"`
}

type settingsAudit struct {
	Verifications int `json:"verifications"`
}

type applicationsAudit struct {
	Added   int    `json:"added"`
	Removed int64  `json:"removed"`
	Change  string `json:"change"`
}

type scopeReviewAudit struct {
	Revision int    `json:"revision"`
	Reason   string `json:"reason"`
	ByAdmin  bool   `json:"by_admin"`
	Stamp    string `json:"stamp"`
}

type changeCreateAudit struct {
	Number  string   `json:"number"`
	Aliases []string `json:"aliases"`
	Element string   `json:"element"`
}
