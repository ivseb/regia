package element

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
)

// ContentLock registra il controllo del contenuto fermo per un tipo di elemento.
func (s *Service) ContentLock(typeKey string, fn core.ContentLockFunc) {
	if s.ContentLocks == nil {
		s.ContentLocks = map[string][]core.ContentLockFunc{}
	}
	s.ContentLocks[typeKey] = append(s.ContentLocks[typeKey], fn)
}

// ContentLocked dice perché il contenuto dell'elemento non si cambia (nil se si cambia), senza guardare chi chiede.
func (s *Service) ContentLocked(ctx context.Context, tx pgx.Tx, el *core.Element) error {
	for _, fn := range s.ContentLocks[el.TypeKey] {
		if err := fn(ctx, tx, el); err != nil {
			return err
		}
	}
	return nil
}

// CheckContent è ContentLocked per una persona: chi amministra l'organizzazione cambia d'ufficio anche un
// contenuto fermo. Lo usano i moduli che scrivono il contenuto fuori da Update (per esempio le aree toccate).
func (s *Service) CheckContent(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) error {
	return contentByAdmin(ctx, tx, actor, el, s.ContentLocked(ctx, tx, el))
}

// contentByAdmin lascia passare chi amministra su un contenuto fermo, e lo segna nella storia una volta.
func contentByAdmin(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, err error) error {
	var ve *core.ValidationError
	if err == nil || !config.ActsAsAdmin(actor) || !errors.As(err, &ve) {
		return err
	}
	return config.RecordByAdmin(ctx, tx, actor, config.ByAdmin{Action: "element.edit_frozen", ElementID: el.ID, Once: true,
		Extra: map[string]any{"why": ve.Code}})
}
