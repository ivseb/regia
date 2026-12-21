package risk

import "regia/internal/modules/risk"

// entityList è la risposta dell'elenco delle entità del registro, con i tipi proposti e il permesso di modifica.
type entityList struct {
	Items       []risk.Entity `json:"items"`
	EntityTypes []string      `json:"entity_types"`
	CanEdit     bool          `json:"can_edit"`
}

// voluntaryNotificationRequest apre una notifica volontaria su un incidente.
type voluntaryNotificationRequest struct {
	Kind string `json:"kind"`
}

// regulationsRequest imposta le norme a cui è soggetta l'organizzazione.
type regulationsRequest struct {
	Dora bool `json:"dora"`
}
