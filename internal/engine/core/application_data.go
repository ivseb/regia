package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ApplicationChangedEvent descrive una modifica dei dati di un'applicazione che ha cambiato
// qualcosa (criticità, classificazione dei dati, hosting, funzione critica). I dati
// dell'applicazione non passano da elements.update, quindi non fanno scattare «campi cambiati»:
// il modulo dell'architettura chiama questo aggancio, così le valutazioni che li leggevano si
// possono segnare «da rivedere».
type ApplicationChangedEvent struct {
	ApplicationID  string
	ApplicationKey string
	Before, After  Facts    // i fatti dell'applicazione prima e dopo
	Changed        []string // chiavi dei fatti cambiati (criticita, data_classification, hosting, critical_function)
	Actor          Actor
}

// ApplicationChangedFunc reagisce a una modifica dei dati dell'applicazione nella stessa transazione.
type ApplicationChangedFunc func(ctx context.Context, tx pgx.Tx, ev ApplicationChangedEvent) error
