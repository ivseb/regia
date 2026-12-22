package testmgmt

import (
	"regia/internal/engine/approval"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/testmgmt"
)

// itemsDTO è la risposta di un elenco: l'interfaccia legge sempre «items».
type itemsDTO[T any] struct {
	Items []T `json:"items"`
}

// idDTO è la risposta di una creazione che restituisce solo l'identificativo.
type idDTO struct {
	ID string `json:"id"`
}

// acceptanceSignDTO è ciò che si firma quando il passo riguarda un'accettazione di collaudo.
type acceptanceSignDTO struct {
	Kind    string                     `json:"kind"`
	Review  *testmgmt.AcceptanceReview `json:"review"`
	Decided *approval.StepDecision     `json:"decided"`
	Asked   *approval.StepAskedBy      `json:"asked"`
}

// pageSignDTO è ciò che si firma quando il passo riguarda una pagina di conoscenza.
type pageSignDTO struct {
	Kind    string                 `json:"kind"`
	Page    *knowledge.PageToSign  `json:"page"`
	Decided *approval.StepDecision `json:"decided"`
	Asked   *approval.StepAskedBy  `json:"asked"`
}
