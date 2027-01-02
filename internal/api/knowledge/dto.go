package knowledge

import (
	"regia/internal/ai/wiki"
	"regia/internal/modules/knowledge"
)

// itemList è la risposta di un elenco: gli elementi stanno sotto «items».
type itemList[T any] struct {
	Items []T `json:"items"`
}

func listOf[T any](items []T) itemList[T] { return itemList[T]{items} }

// searchPage sono le pagine trovate in uno spazio; more dice che ce ne sono altre oltre quelle mostrate.
type searchPage struct {
	Items []knowledge.SearchHit `json:"items"`
	More  bool                  `json:"more"`
}

// audienceChoices sono i gruppi e i ruoli da scegliere come pubblico di una campagna di lettura.
type audienceChoices struct {
	Groups []knowledge.AudienceOption `json:"groups"`
	Roles  []knowledge.AudienceOption `json:"roles"`
}

// wikiHome è la risposta della home della wiki personale; i campi seguono l'ordine alfabetico delle chiavi.
type wikiHome struct {
	AI            wikiAI         `json:"ai"`
	ContextTokens int            `json:"context_tokens"`
	Pages         []wiki.Summary `json:"pages"`
	Shared        []wiki.Summary `json:"shared"`
	State         wiki.State     `json:"state"`
}

// wikiPageEnvelope contiene una pagina della wiki sotto «page».
type wikiPageEnvelope struct {
	Page *wiki.Page `json:"page"`
}

// wikiPageDetail è la pagina con gli elementi citati.
type wikiPageDetail struct {
	Page *wiki.Page `json:"page"`
	Refs []wiki.Ref `json:"refs"`
}

// wikiOwnPageDetail è la pagina di chi la possiede: aggiunge le condivisioni.
type wikiOwnPageDetail struct {
	Page   *wiki.Page   `json:"page"`
	Refs   []wiki.Ref   `json:"refs"`
	Shares []wiki.Share `json:"shares"`
}

// wikiAdded è la pagina appena aggiunta, in forma breve.
type wikiAdded struct {
	Page wikiAddedPage `json:"page"`
}

type wikiAddedPage struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Version int    `json:"version"`
}

// wikiPromoted è la chiave della pagina Knowledge nata dalla wiki.
type wikiPromoted struct {
	Key string `json:"key"`
}
