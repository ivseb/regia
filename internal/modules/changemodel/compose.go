package changemodel

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/changemodel/internal/changemodelsql"
	"regia/internal/modules/governance"
)

// composeAgenda: i punti che dipendono dai modelli. Per il CAB, alla convocazione, le proposte di revoca
// dei modelli approvati. L'approvazione di un modello nuovo non serve qui: è un passo dell'organo e la
// iscrive l'ordine del giorno automatico.
func (s *Service) composeAgenda(ctx context.Context, tx pgx.Tx, actor engine.Actor, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	if c.BodyKind != "cab" {
		return nil, nil
	}
	if err := s.ExpireDue(ctx, tx, actor); err != nil {
		return nil, err
	}
	out, err := s.revocations(ctx, tx)
	if err != nil {
		return nil, err
	}
	more, err := s.changePoints(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	return append(out, more...), nil
}

// revocations: le proposte di revoca dei modelli approvati.
func (s *Service) revocations(ctx context.Context, tx pgx.Tx) ([]governance.AgendaPoint, error) {
	ids, err := changemodelsql.New(tx).RevocationElementIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]governance.AgendaPoint, 0, len(ids))
	for _, id := range ids {
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: governance.PurposeRevoke})
	}
	return out, nil
}

// changePoints: i punti sui change (per il CAB, alla convocazione). I change autorizzati da un modello
// standard e arrivati in produzione dall'ultima seduta: «sample_size» a sorte per un controllo a campione, gli
// altri per informazione. Le emergenze autorizzate dal CAB ristretto, finché nessuna seduta ha deciso la loro
// revisione, per la revisione a posteriori. Stanno nell'anagrafica dei rilasci (changes): il tipo del change
// non serve a questo pacchetto.
func (s *Service) changePoints(ctx context.Context, tx pgx.Tx, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	q := changemodelsql.New(tx)
	std, err := q.StandardChangePoints(ctx, changemodelsql.StandardChangePointsParams{Since: c.Since, MeetingID: c.MeetingID})
	if err != nil {
		return nil, err
	}
	var out []governance.AgendaPoint
	for i, id := range std {
		purpose := governance.PurposeInfo
		if i < c.SampleSize {
			purpose = governance.PurposeSample
		}
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: purpose})
	}
	emerg, err := q.EmergencyChangePoints(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range emerg {
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: governance.PurposePostReview})
	}
	return out, nil
}
