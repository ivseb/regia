// Package contract definisce il risultato comune per confrontare le query sullo stesso insieme di dati.
package contract

// Estimate conserva i valori nulli della stima e del driver.
type Estimate struct {
	High   *int64
	Driver *string
}

// Unit rappresenta una riga della ricerca delle unità organizzative.
type Unit struct {
	ID, Name, Kind string
	Code, ParentID *string
}
