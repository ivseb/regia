package importer

// itemsResponse è la risposta delle liste: l'elenco sta nella chiave «items».
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// startInput è il corpo facoltativo dell'avvio: il token dell'API si inserisce di nuovo dopo un riavvio.
type startInput struct {
	Token string `json:"token"`
	Email string `json:"email"`
}
