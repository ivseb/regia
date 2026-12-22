package programs

import "encoding/json"

// DefectView è un bug condiviso come lo legge l'elenco. I campi seguono l'ordine alfabetico delle
// chiavi: è l'ordine in cui il documento è sempre stato serializzato.
type DefectView struct {
	Actions     []string           `json:"actions"`
	Application string             `json:"application"`
	Environment string             `json:"environment"`
	Expected    string             `json:"expected"`
	Headline    string             `json:"headline"`
	ID          string             `json:"id"`
	Impact      string             `json:"impact"`
	Observed    string             `json:"observed"`
	Origin      string             `json:"origin"`
	Program     string             `json:"program"`
	Ref         string             `json:"ref"`
	Revision    int                `json:"revision"`
	Severity    string             `json:"severity"`
	Stage       string             `json:"stage"`
	Team        string             `json:"team"`
	Technical   bool               `json:"technical"`
	Updates     []DefectUpdateView `json:"updates"`
	Urgency     string             `json:"urgency"`
	Verifier    bool               `json:"verifier"`
	Version     string             `json:"version"`
}

// DefectUpdateView è una modifica del bug; At è la data già resa come testo dal database.
type DefectUpdateView struct {
	Action   string `json:"action"`
	At       string `json:"at"`
	File     string `json:"file"`
	ID       string `json:"id"`
	Internal bool   `json:"internal"`
	Message  string `json:"message"`
	Name     string `json:"name"`
}

// defectNotice è il dato dell'avviso: contiene solo il riferimento interno al bug.
type defectNotice struct {
	Defect string `json:"_defect"`
}

// reasonPayload è il dato scritto nel registro per le azioni dei programmi.
type reasonPayload struct {
	Reason string `json:"reason"`
}

// saveResult è l'esito del salvataggio: le persone coinvolte prima e dopo sono documenti composti dal
// database. I campi seguono l'ordine alfabetico delle chiavi, come il documento che sostituiscono.
type saveResult struct {
	After  json.RawMessage `json:"after"`
	Before json.RawMessage `json:"before"`
	ID     string          `json:"id"`
}
