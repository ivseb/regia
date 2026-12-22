package automation

// UpdateInput: solo i campi valorizzati cambiano. Version è obbligatoria (lock ottimistico).
type UpdateInput struct {
	Version  int
	Title    *string
	BodyText *string
	Fields   map[string]any
	// Manual: la modifica è fatta a mano (scheda, modifica in blocco, board): vale il controllo degli elementi
	// chiusi e delle richieste in approvazione (CheckEditable). Import, regole e moduli non lo impostano.
	Manual bool
}
