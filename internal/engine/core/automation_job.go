package core

// --- Date dell'elemento ---

// DateSource è una data dell'elemento a cui si può legare un evento «at:».
type DateSource struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Source: base (scadenza, inizio) | field (campo data del tipo) | module.
	Source string `json:"source"`
	Sql    string `json:"-"` // select element_id, at …
}
