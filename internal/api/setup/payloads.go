package setup

import (
	"regia/internal/modules/reviews"
	"regia/internal/modules/setup"
)

// Dati scritti nel registro dalle azioni della configurazione guidata e risposte a elenco:
// i nomi dei campi sono il contratto letto da chi consulta il registro e dall'interfaccia.

type stepReviewPayload struct {
	Step     string `json:"step"`
	Reviewed bool   `json:"reviewed"`
}

type processRestorePayload struct {
	Process     string `json:"process"`
	FromVersion int    `json:"from_version"`
}

type catalogVerifyPayload struct {
	Catalog string `json:"catalog"`
}

type assignmentPayload struct {
	Owner    string `json:"owner"`
	State    string `json:"state"`
	Revision int    `json:"revision"`
}

type startPayload struct {
	Choice  string   `json:"choice"`
	Finance bool     `json:"finance"`
	Models  []string `json:"models"`
	New     int      `json:"new"`
	Present int      `json:"present"`
}

type modelApplyCLIPayload struct {
	Model string              `json:"model"`
	CLI   bool                `json:"cli"`
	Lean  *reviews.LeanResult `json:"lean"`
}

type modelApplyPayload struct {
	Model   string `json:"model"`
	New     int    `json:"new"`
	Present int    `json:"present"`
}

type trialPayload struct {
	Blocked  int  `json:"blocked"`
	Warnings int  `json:"warnings"`
	Ready    bool `json:"ready"`
}

type typeArchivePayload struct {
	Type    string   `json:"type"`
	Changed []string `json:"changed"`
	Model   string   `json:"model"`
}

type assignmentList struct {
	Items []setup.Assignment `json:"items"`
}

type modelRow struct {
	Key       string `json:"key"`
	Available bool   `json:"available"`
	Applied   bool   `json:"applied"`
}

type modelList struct {
	Items []modelRow `json:"items"`
}

// copyPayload resta nel registro dell'organizzazione che riceve la configurazione.
type copyPayload struct {
	SourceTenantID string `json:"source_tenant_id"`
	Objects        int    `json:"objects"`
}

// copySourcePayload resta nel registro dell'organizzazione da cui si copia.
type copySourcePayload struct {
	TargetTenantID string `json:"target_tenant_id"`
	Objects        int    `json:"objects"`
}
