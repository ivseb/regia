package grc

import "regia/internal/modules/grc"

// itemList è la risposta degli elenchi: la chiave «items» con la lista, anche vuota o nulla
// come la restituisce il servizio.
type itemList[T any] struct {
	Items []T `json:"items"`
}

func listOf[T any](items []T) itemList[T] { return itemList[T]{Items: items} }

// mappingList accompagna le corrispondenze con i nomi delle relazioni per l'interfaccia.
type mappingList struct {
	Items     []grc.MappingView `json:"items"`
	Relations map[string]string `json:"relations"`
}

// mappingImportResult dice quante corrispondenze sono state create su quante righe lette.
type mappingImportResult struct {
	Created int `json:"created"`
	Rows    int `json:"rows"`
}

// recipeDeleted dice quante campagne usavano la ricetta eliminata.
type recipeDeleted struct {
	Campaigns int `json:"campaigns"`
}
