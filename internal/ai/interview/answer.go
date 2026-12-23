package interview

import (
	"encoding/json"
	"strings"
)

// answer è la risposta com'è scritta dal modello. Un modello piccolo mette un numero dove serve un testo e "" dove
// serve un oggetto: si legge ciò che si può e il resto vale come assente.
type answer struct {
	Reply    text  `json:"reply"`
	Fields   texts `json:"fields"`
	Form     texts `json:"form"`
	By       text  `json:"by"`
	Question text  `json:"question"`
	About    text  `json:"about"`
	Choices  list  `json:"choices"`
	Ask      texts `json:"ask"`
}

// text accetta anche numeri e valori logici; elenchi e oggetti non servono.
type text string

// UnmarshalJSON legge un testo, un numero o un valore logico; il resto diventa vuoto.
func (t *text) UnmarshalJSON(raw []byte) error {
	var s string
	switch {
	case json.Unmarshal(raw, &s) == nil:
	case raw[0] != '{' && raw[0] != '[':
		s = string(raw)
	}
	*t = text(strings.TrimSpace(s))
	return nil
}

// texts è un oggetto di testi, per chiave.
type texts map[string]text

// UnmarshalJSON lascia vuoto ciò che non è un oggetto.
func (t *texts) UnmarshalJSON(raw []byte) error {
	var m map[string]text
	if json.Unmarshal(raw, &m) == nil {
		*t = m
	}
	return nil
}

// list è un elenco di testi.
type list []text

// UnmarshalJSON lascia vuoto ciò che non è un elenco.
func (l *list) UnmarshalJSON(raw []byte) error {
	var v []text
	if json.Unmarshal(raw, &v) == nil {
		*l = v
	}
	return nil
}
