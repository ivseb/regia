package work

import "regia/internal/ai"

// itemsDTO è la risposta con l'elenco sotto la chiave «items».
type itemsDTO[T any] struct {
	Items []T `json:"items"`
}

// watcherAddAuditDTO: chi è stato aggiunto agli osservatori, nel registro di audit.
type watcherAddAuditDTO struct {
	Key      string `json:"key"`
	MemberID string `json:"member_id"`
}

// watcherRemoveAuditDTO: chi è stato tolto dagli osservatori e se l'ha fatto da sé, nel registro di audit.
type watcherRemoveAuditDTO struct {
	Key      string `json:"key"`
	MemberID string `json:"member_id"`
	Self     bool   `json:"self"`
}

// stAIAccept è una proposta di story accettata, con le eventuali modifiche della persona.
type stAIAccept struct {
	ID          string   `json:"id"`
	Title       *string  `json:"title"`
	Description *string  `json:"description"`
	Criteria    *string  `json:"criteria"`
	Points      *float64 `json:"points"`
	// NoPoints: la persona ha tolto la stima.
	NoPoints bool `json:"no_points"`
}

// stAIDecideInput: le proposte da creare e quelle da scartare.
type stAIDecideInput struct {
	Accept  []stAIAccept `json:"accept"`
	Discard []string     `json:"discard"`
}

type stAICreated struct {
	ID       string `json:"id"`
	StoryID  string `json:"story_id"`
	StoryKey string `json:"story_key"`
	Title    string `json:"title"`
	Edited   bool   `json:"edited"`
}

type stAIFailed struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Error string `json:"error"`
}

// stAIDecideResult è l'esito delle decisioni: story create, fallite, scartate e proposte ancora aperte.
type stAIDecideResult struct {
	Created   []stAICreated      `json:"created"`
	Failed    []stAIFailed       `json:"failed"`
	Discarded int                `json:"discarded"`
	Proposals []ai.StoryProposal `json:"proposals"`
}
