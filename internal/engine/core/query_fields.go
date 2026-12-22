package core

// QueryField è un campo di query offerto da un modulo. Il motore compone gli SQL con i
// filtri e la strategia di prestazioni (filtri risolti in id o predicati sull'indice).
type QueryField struct {
	Key   string   // chiave canonica, es. "team"
	Names []string // nomi accettati (italiano e inglese); il primo è quello proposto
	Label string   // descrizione per l'autocompletamento
	Kind  string   // "ref" (valori risolti in id) | "date"
	// Source è una sottoquery con le colonne (element_id, v): per ogni elemento i valori
	// del campo. v è un uuid per "ref", un timestamptz (o date, con DateOnly) per "date".
	// Deve usare colonne indicizzate su element_id e su v: le condizioni si spingono
	// dentro la sottoquery (anche dentro i rami di una union all).
	Source string
	// DateOnly: v è di tipo date (le date si confrontano come giorni, con l'indice).
	DateOnly bool
	// RefType: i valori sono elementi di questo tipo, per chiave (APP-3).
	RefType string
	// RefTitles: anche per titolo esatto (solo per tipi con pochi elementi: si scorre il tipo).
	RefTitles bool
	// Lookup risolve i nomi di oggetti che non sono elementi (o codici alternativi):
	// "select id::text, nome from ... where lower(nome) = any($1)" ($1 in minuscolo).
	Lookup string
	// Suggest propone valori: "select valore, dettaglio from ... where valore ilike $1 order by ... limit $2".
	Suggest string
	// Types: i tipi di elemento a cui il campo si applica (vuoto = tutti). Il filtro visuale
	// propone in cima i campi del tipo della lista.
	Types []string
}
