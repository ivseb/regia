package lifecycle

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
)

// Effetti di una modifica dei campi che vanno detti prima di salvarla.
//
// Nella scheda una scelta singola si salva con un clic. Per quasi tutti i campi va bene: si torna indietro con un
// altro clic. Alcuni però decidono il processo dell'elemento (la metodologia «Correttiva», variant.go), lo spostano
// di fase con una regola «change:<campo>», o chiudono valutazioni e documenti che non servono più: lì un clic
// sbagliato costa. Non si indovina quali campi sono: si fa la modifica nella transazione, si guarda che cosa è
// successo e, se chi salva ha chiesto di essere avvisato, si annulla tutto e si elencano gli effetti.

// ChangeEffects è ciò che una modifica fa oltre a scrivere i campi. Vuoto = niente da confermare.
type ChangeEffects struct {
	ProcessFrom string   `json:"process_from,omitempty"` // il processo cambia: da
	ProcessTo   string   `json:"process_to,omitempty"`   // … a
	PhaseFrom   string   `json:"phase_from,omitempty"`   // la fase cambia: da
	PhaseTo     string   `json:"phase_to,omitempty"`     // … a
	Reviews     []string `json:"reviews,omitempty"`      // valutazioni aperte che si chiudono come non più necessarie
	Documents   []string `json:"documents,omitempty"`    // documenti del piano che non sono più richiesti
	Phases      []string `json:"phases,omitempty"`       // fasi che escono dal piano del progetto
}

// Empty dice se non c'è niente da confermare.
func (e ChangeEffects) Empty() bool {
	return e.ProcessTo == "" && e.PhaseTo == "" && len(e.Reviews) == 0 && len(e.Documents) == 0 && len(e.Phases) == 0
}

// ErrConfirmChange: la modifica ha effetti da confermare. Chi la riceve annulla la transazione.
type ErrConfirmChange struct{ Effects ChangeEffects }

// Error dice che la scelta ha effetti collaterali da confermare; gli effetti sono in Effects.
func (e *ErrConfirmChange) Error() string {
	return "questa scelta cambia anche altro: va confermata"
}

// UpdateAsking è Update, ma se la modifica ha effetti da confermare restituisce ErrConfirmChange: la transazione va
// annullata e niente resta scritto.
func (s *Service) UpdateAsking(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string, in automation.UpdateInput) (*core.Element, error) {
	before, err := s.Get(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	last, err := elementsql.New(tx).MaxActivityID(ctx, before.ID)
	if err != nil {
		return nil, err
	}
	after, err := s.Update(ctx, tx, actor, before.ID, in)
	if err != nil {
		return nil, err
	}
	eff, err := effectsOf(ctx, tx, before, after, last)
	if err != nil {
		return nil, err
	}
	if !eff.Empty() {
		return nil, &ErrConfirmChange{Effects: eff}
	}
	return after, nil
}

func effectsOf(ctx context.Context, tx pgx.Tx, before, after *core.Element, last int64) (ChangeEffects, error) {
	var eff ChangeEffects
	q := elementsql.New(tx)
	if before.ProcessVersionID != nil && after.ProcessVersionID != nil && *before.ProcessVersionID != *after.ProcessVersionID {
		// Il confronto è sul processo, non sulla versione: un passaggio di versione non è un'altra strada.
		names, err := q.ProcessNamesOfVersions(ctx, elementsql.ProcessNamesOfVersionsParams{
			FromVersion: *before.ProcessVersionID, ToVersion: *after.ProcessVersionID})
		if err != nil {
			return eff, err
		}
		eff.ProcessFrom, eff.ProcessTo = names.FromName, names.ToName
		if eff.ProcessFrom == eff.ProcessTo {
			eff.ProcessFrom, eff.ProcessTo = "", ""
		}
	}
	if before.State != after.State {
		eff.PhaseFrom, eff.PhaseTo = before.State, after.State
	}
	rows, err := q.ListChangeEffectActivities(ctx, elementsql.ListChangeEffectActivitiesParams{ElementID: after.ID, After: last})
	if err != nil {
		return eff, err
	}
	for _, r := range rows {
		switch r.What {
		case "not_needed":
			eff.Reviews = append(eff.Reviews, r.Name)
		case "phase_skipped":
			eff.Phases = append(eff.Phases, r.Name)
		default:
			eff.Documents = append(eff.Documents, r.Name)
		}
	}
	return eff, nil
}
