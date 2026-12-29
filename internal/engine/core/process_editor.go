package core

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Editor visuale dei processi.
// Qui ci sono i metadati che servono all'editor (ruoli, gruppi, controlli, politiche
// di approvazione, fatti disponibili, tipi di azione delle regole), il catalogo per
// creare un processo (tipi e pacchetti di partenza) e la validazione senza salvataggio.
// I moduli descrivono i loro fatti, le loro azioni e i loro pacchetti con
// DescribeFacts, DescribeAction e Starter, alla registrazione.

// FactInfo descrive un fatto usabile nelle condizioni.
type FactInfo struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`              // text | number | bool | date | presence
	Example string   `json:"example,omitempty"` // valore di esempio (da un elemento del tipo, se c'è)
	Values  []string `json:"values,omitempty"`  // valori suggeriti
	// Live legge i valori suggeriti e gli altri modi di scriverli quando li decide l'organizzazione.
	Live func(ctx context.Context, tx pgx.Tx) (values, aliases []string, err error) `json:"-"`
	// ValueNames: il nome leggibile dei valori che sono codici (valore → nome), scritto in italiano
	// come Name e portato nella lingua di chi chiama. Le condizioni salvate tengono il codice: il
	// nome serve solo a mostrarle a parole e a proporre i valori nell'editor.
	ValueNames map[string]string `json:"value_names,omitempty"`
	// Aliases: gli altri modi di scrivere un valore che le condizioni riconoscono oltre a Values (il nome italiano
	// accanto al codice). Non si propongono: servono a non segnalare come sbagliata una condizione che funziona.
	Aliases []string `json:"aliases,omitempty"`
	Source  string   `json:"source"` // base | modulo | campo | ruolo | elemento
	// Advanced: dato fuori contesto (es. un ruolo che nessun elemento del tipo usa). L'editor lo
	// mostra solo in modalità «avanzato».
	Advanced bool `json:"advanced,omitempty"`
	// Input: lo scrive una persona sull'elemento. Gli altri dati li calcola il programma e non ha senso
	// chiedere a qualcuno di compilarli.
	Input bool `json:"input,omitempty"`
	// Off: lo alimenta un modulo spento; una condizione che lo usa non ferma nessuno.
	Off bool `json:"off,omitempty"`
}

// ActionField è un parametro di un tipo di azione delle regole.
type ActionField struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Kind     string `json:"kind"` // role | group | member | phase | bool | text
	Required bool   `json:"required,omitempty"`
	Help     string `json:"help,omitempty"`
}

// ActionSchema descrive un tipo di azione delle regole per l'editor. Un tipo che
// l'editor non conosce si modifica con un modulo generico chiave/valore.
type ActionSchema struct {
	Kind        string        `json:"kind"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Fields      []ActionField `json:"fields"`
	// OneOf: parametri alternativi, ne va indicato esattamente uno (es. gruppo oppure membro).
	OneOf []string `json:"one_of,omitempty"`
	// Off: è di un modulo spento, quindi non ha effetto.
	Off bool `json:"off,omitempty"`
}

// editorRegistry raccoglie le descrizioni registrate dai moduli all'avvio.
type editorRegistry struct {
	Mu       sync.RWMutex
	Facts    map[string][]FactInfo // per chiave del tipo
	ModFacts map[string][]FactInfo // per modulo, per i tipi senza fatti propri
	Inputs   map[string][]string   // dati scritti dalle persone, per chiave del tipo
	Fixed    map[string][]string   // fasi che il programma cerca per nome, per chiave del tipo
	Actions  []ActionSchema
	Starters []Bundle
	Dates    map[string][]DateSource  // date dei moduli per gli eventi «at:», per chiave del tipo
	Parents  map[string][]ParentFacts // campi di un altro elemento offerti come fatti con prefisso (parent_facts.go)
}
