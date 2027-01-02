package risk

import (
	"time"

	"regia/internal/modules/risk"
)

// itemsResponse è la risposta degli elenchi.
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

func itemsOf[T any](items []T) itemsResponse[T] { return itemsResponse[T]{Items: items} }

// incidentListResponse è l'elenco degli incidenti: Partial dice che chi guarda non legge il tipo
// per permesso e vede solo gli incidenti in cui è coinvolto.
type incidentListResponse struct {
	Items   []risk.IncidentItem `json:"items"`
	More    bool                `json:"more"` // ce ne sono altri, più vecchi di quelli dati
	Partial bool                `json:"partial"`
}

// schemePreviewResponse è l'esito dell'anteprima di uno schema; Result manca se non c'è un incidente su cui provarlo.
type schemePreviewResponse struct {
	Result *risk.SchemeResult `json:"result"`
	Valid  bool               `json:"valid"`
}

// draftExport è la bozza di notifica esportata in JSON. I campi stanno in ordine alfabetico
// di chiave, come li scriveva la mappa che sostituisce: il file prodotto non cambia.
type draftExport struct {
	Content       string             `json:"content"`
	CreatedAt     time.Time          `json:"created_at"`
	CreatedBy     string             `json:"created_by"`
	Fields        []risk.NoticeField `json:"fields"`
	Format        string             `json:"format"`
	Incident      string             `json:"incident"`
	IncidentTitle string             `json:"incident_title"`
	Scheme        string             `json:"scheme"`
	SchemeName    string             `json:"scheme_name"`
	Source        string             `json:"source"`
	Sources       []string           `json:"sources"`
	Stage         string             `json:"stage"`
	StageName     string             `json:"stage_name"`
	Submitted     bool               `json:"submitted"`
	Version       int                `json:"version"`
}
