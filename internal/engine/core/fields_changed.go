package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// FieldsChangedEvent descrive una modifica dei campi di un elemento che ha davvero cambiato
// qualcosa: campi scritti a mano, da una regola, da una valutazione (SetFieldsBySystem) o
// ricalcolati (campi calcolati). Lo ricevono i moduli che reagiscono ai dati, per esempio il
// piano documentale (documenti richiesti secondo la dimensione) o le valutazioni concluse che
// usavano quel dato e vanno riviste.
type FieldsChangedEvent struct {
	Element *Element       // l'elemento dopo la modifica
	Before  map[string]any // i campi prima della modifica
	Changed []string       // chiavi dei campi cambiati ("titolo" per il titolo)
	Actor   Actor
	ByRule  bool   // la modifica l'ha fatta un'azione di regola o di sistema
	Origin  string // chi ha scritto, se noto: per esempio «valutazione VAL-12» (vedi SetFieldsBySystem)
}

// FieldsChangedFunc reagisce a una modifica dei campi nella stessa transazione.
type FieldsChangedFunc func(ctx context.Context, tx pgx.Tx, ev FieldsChangedEvent) error
