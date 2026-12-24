package reviews

import (
	"encoding/json"

	"regia/internal/modules/reviews"
)

// Corpi delle richieste e delle risposte del modulo. I campi delle risposte seguono l'ordine
// alfabetico delle chiavi JSON, come quando erano mappe.

// configOut è la configurazione delle valutazioni per la pagina delle impostazioni.
type configOut struct {
	CanEdit         bool                 `json:"can_edit"`
	OutcomesDefault []reviews.Outcome    `json:"outcomes_default"`
	Templates       []reviews.Template   `json:"templates"`
	Triggers        []reviews.Trigger    `json:"triggers"`
	Types           []reviews.ReviewType `json:"types"`
}

type problemsOut struct {
	Problems []reviews.Problem `json:"problems"`
}

type dossierFieldsOut struct {
	Fields []reviews.DossierField `json:"fields"`
}

type historyOut struct {
	Items []reviews.AnswerHistory `json:"items"`
}

// definitionIn porta la definizione di un modello da controllare.
type definitionIn struct {
	Definition json.RawMessage `json:"definition"`
}

// draftIn è la bozza di un modello con le note della versione.
type draftIn struct {
	Definition json.RawMessage `json:"definition"`
	Notes      string          `json:"notes"`
}

type noteIn struct {
	Note string `json:"note"`
}

type notesIn struct {
	Notes string `json:"notes"`
}

type openReviewIn struct {
	Type   string `json:"type"`
	Impact string `json:"impact"`
}

type assignIn struct {
	MemberID string `json:"member_id"`
}

type aiProposeIn struct {
	Section string `json:"section"`
}

type aiDecideIn struct {
	Decisions []reviews.AIDecision `json:"decisions"`
}

// areasOut è l'elenco delle competenze su cui si chiedono pareri.
type areasOut struct {
	Items []reviews.Area `json:"items"`
}
