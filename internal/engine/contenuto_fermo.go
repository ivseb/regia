package engine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Contenuto fermo.
//
// Un modulo può dire che, da un certo punto in poi, il contenuto di un elemento del suo tipo non si cambia più a
// mano: titolo, descrizione, campi, dati del modulo, perimetro. Il caso di partenza è la richiesta entrata in
// portafoglio, se l'organizzazione ha scelto così (modules/demand/congelata.go): da lì il perimetro lo cambia una
// change request del progetto. Commenti, allegati, osservatori e ruoli non passano da qui, come per CheckEditable.
//
// Il motore non conosce la regola: chiama i controlli registrati per il tipo. Chi amministra l'organizzazione
// passa d'ufficio, e la storia lo segna una volta.

// ContentLockFunc dice se il contenuto dell'elemento è fermo: nil se si può cambiare, altrimenti l'errore di
// validazione da mostrare (con il suo codice).
type ContentLockFunc func(ctx context.Context, tx pgx.Tx, el *Element) error

// ContentLock registra il controllo del contenuto fermo per un tipo di elemento.
func (s *Service) ContentLock(typeKey string, fn ContentLockFunc) {
	if s.contentLocks == nil {
		s.contentLocks = map[string][]ContentLockFunc{}
	}
	s.contentLocks[typeKey] = append(s.contentLocks[typeKey], fn)
}

// ContentLocked dice perché il contenuto dell'elemento non si cambia (nil se si cambia), senza guardare chi chiede.
func (s *Service) ContentLocked(ctx context.Context, tx pgx.Tx, el *Element) error {
	for _, fn := range s.contentLocks[el.TypeKey] {
		if err := fn(ctx, tx, el); err != nil {
			return err
		}
	}
	return nil
}

// CheckContent è ContentLocked per una persona: chi amministra l'organizzazione cambia d'ufficio anche un
// contenuto fermo. Lo usano i moduli che scrivono il contenuto fuori da Update (per esempio le aree toccate).
func (s *Service) CheckContent(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	return contentByAdmin(ctx, tx, actor, el, s.ContentLocked(ctx, tx, el))
}

// contentByAdmin lascia passare chi amministra su un contenuto fermo, e lo segna nella storia una volta.
func contentByAdmin(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, err error) error {
	var ve *ValidationError
	if err == nil || !ActsAsAdmin(actor) || !errors.As(err, &ve) {
		return err
	}
	return RecordByAdmin(ctx, tx, actor, ByAdmin{Action: "element.edit_frozen", ElementID: el.ID, Once: true,
		Extra: map[string]any{"why": ve.Code}})
}
