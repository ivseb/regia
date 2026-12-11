package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Effetti di una modifica dei campi che vanno detti prima di salvarla.
//
// Nella scheda una scelta singola si salva con un clic. Per quasi tutti i campi va bene: si torna indietro con un
// altro clic. Alcuni però decidono il processo dell'elemento (la metodologia «Correttiva», variante.go), lo spostano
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

func (e *ErrConfirmChange) Error() string {
	return "questa scelta cambia anche altro: va confermata"
}

// UpdateAsking è Update, ma se la modifica ha effetti da confermare restituisce ErrConfirmChange: la transazione va
// annullata e niente resta scritto.
func (s *Service) UpdateAsking(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput) (*Element, error) {
	before, err := s.Get(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	var last int64
	if err := tx.QueryRow(ctx, "select coalesce(max(id), 0) from activities where element_id = $1", before.ID).Scan(&last); err != nil {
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

func effectsOf(ctx context.Context, tx pgx.Tx, before, after *Element, last int64) (ChangeEffects, error) {
	var eff ChangeEffects
	if before.ProcessVersionID != nil && after.ProcessVersionID != nil && *before.ProcessVersionID != *after.ProcessVersionID {
		// Il confronto è sul processo, non sulla versione: un passaggio di versione non è un'altra strada.
		if err := tx.QueryRow(ctx, `select a.name, b.name from process_versions va
			join process_definitions a on a.tenant_id = va.tenant_id and a.id = va.process_id,
			process_versions vb join process_definitions b on b.tenant_id = vb.tenant_id and b.id = vb.process_id
			where va.id = $1 and vb.id = $2`, *before.ProcessVersionID, *after.ProcessVersionID).Scan(&eff.ProcessFrom, &eff.ProcessTo); err != nil {
			return eff, err
		}
		if eff.ProcessFrom == eff.ProcessTo {
			eff.ProcessFrom, eff.ProcessTo = "", ""
		}
	}
	if before.State != after.State {
		eff.PhaseFrom, eff.PhaseTo = before.State, after.State
	}
	rows, err := tx.Query(ctx, `select a.field_key, coalesce(a.added->>'type', d.title, a.added->>'document', '')
		from activities a left join elements d on d.tenant_id = a.tenant_id and a.kind = 'pianodoc' and d.id::text = a.added->>'deliverable'
		where a.element_id = $1 and a.id > $2
		  and ((a.kind = 'review' and a.field_key = 'not_needed') or (a.kind = 'pianodoc' and a.field_key in ('not_required', 'phase_skipped')))
		order by a.id`, after.ID, last)
	if err != nil {
		return eff, err
	}
	defer rows.Close()
	for rows.Next() {
		var what, name string
		if err := rows.Scan(&what, &name); err != nil {
			return eff, err
		}
		switch what {
		case "not_needed":
			eff.Reviews = append(eff.Reviews, name)
		case "phase_skipped":
			eff.Phases = append(eff.Phases, name)
		default:
			eff.Documents = append(eff.Documents, name)
		}
	}
	return eff, rows.Err()
}
