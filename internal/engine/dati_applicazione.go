package engine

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
	Changed        []string // chiavi dei fatti cambiati (criticita, classificazione_dati, hosting, funzione_critica)
	Actor          Actor
}

// ApplicationChangedFunc reagisce a una modifica dei dati dell'applicazione nella stessa transazione.
type ApplicationChangedFunc func(ctx context.Context, tx pgx.Tx, ev ApplicationChangedEvent) error

// OnApplicationChanged registra una reazione alla modifica dei dati di un'applicazione.
func (s *Service) OnApplicationChanged(fn ApplicationChangedFunc) {
	s.hooks.ApplicationChanged = append(s.hooks.ApplicationChanged, fn)
}

// ApplicationChanged avvisa i moduli registrati (nessuno se non è cambiato niente).
func (s *Service) ApplicationChanged(ctx context.Context, tx pgx.Tx, ev ApplicationChangedEvent) error {
	if len(ev.Changed) == 0 {
		return nil
	}
	for _, fn := range s.hooks.ApplicationChanged {
		if err := fn(ctx, tx, ev); err != nil {
			return err
		}
	}
	return nil
}
