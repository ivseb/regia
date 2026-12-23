package hosting

import "regia/internal/modules/devsecops/declared"

// platformAudit è la traccia di una piattaforma descritta o cambiata.
type platformAudit struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Provider     string `json:"provider"`
	Location     string `json:"location"`
	PatchedBy    string `json:"patched_by"`
	EndOfSupport string `json:"end_of_support"`
}

// protectionAudit è la traccia di una protezione: come è fatta, quando è stata provata, che cosa ferma.
type protectionAudit struct {
	Name          string   `json:"name,omitempty"`
	Kind          string   `json:"kind,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	VerifyDays    int      `json:"verify_days,omitempty"`
	Platforms     []string `json:"platforms,omitempty"`
	Installations []string `json:"installations,omitempty"`
	At            string   `json:"at,omitempty"`
	CVE           string   `json:"cve,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// mergeAudit è la traccia di due piattaforme unite.
type mergeAudit struct {
	Into          string `json:"into"`
	Installations int    `json:"installations"`
}

// settleAudit è la traccia di una differenza con la pipeline decisa da una persona.
type settleAudit struct {
	Accepted bool            `json:"accepted"`
	Same     bool            `json:"same,omitempty"`
	Steps    []declared.Step `json:"steps"`
	Platform string          `json:"platform,omitempty"`
}
