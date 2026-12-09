package changemodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ModelView è un modello come lo vede l'interfaccia.
type ModelView struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	StateCat    string `json:"state_category"`
	Definition
	// Active: il modello vale per i change nuovi adesso (approvato, non scaduto, senza revoca proposta).
	Active bool `json:"active"`
	// Why: perché non vale, in una frase; vuoto se vale.
	Why string `json:"why"`
	// Editable: la definizione si modifica (solo in bozza).
	Editable bool `json:"editable"`
	// Used: quanti change hanno usato il modello per autorizzarsi.
	Used      int       `json:"used"`
	UpdatedAt time.Time `json:"updated_at"`
}

func requireWrite(actor engine.Actor) error {
	if !actor.Has(rbac.ElementWrite) {
		return engine.ErrForbidden
	}
	return nil
}

// modelStatus: il modello vale adesso? (stato, scadenza, revoca proposta). La condizione e la finestra
// dipendono dal change e le valuta Check.
func (s *Service) modelStatus(key, state, cat string, d *Definition, at time.Time) (bool, string) {
	switch {
	case cat != approvedCategory:
		if state == "" {
			state = "bozza"
		}
		return false, "Il modello " + key + " non è approvato (è in «" + state + "»)."
	case d.ValidUntil != nil && *d.ValidUntil < at.Format(time.DateOnly):
		return false, "Il modello " + key + " è scaduto il " + dayIT(*d.ValidUntil) + "."
	case d.RevokeProposedAt != nil:
		return false, "Per il modello " + key + " è stata proposta la revoca: non vale finché il CAB non decide."
	}
	return true, ""
}

func dayIT(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02/01/2006")
}

func (s *Service) view(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ModelView, error) {
	el, err := s.eng.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.NotFound("model", "element", "modello %q inesistente", id)
	}
	d, err := readDefinition(ctx, tx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		d = &Definition{}
	} else if err != nil {
		return nil, err
	}
	v := &ModelView{ID: el.ID, Key: el.Key, Title: el.Title, Description: el.BodyText, State: el.State, StateCat: el.StateCategory,
		Definition: *d, UpdatedAt: el.UpdatedAt, Editable: el.StateCategory == "todo" && actor.Has(rbac.ElementWrite)}
	ok, why := s.modelStatus(el.Key, el.State, el.StateCategory, d, s.now())
	v.Active, v.Why = ok, i18n.Phrase(i18n.Lang(ctx), why)
	if err := tx.QueryRow(ctx, `select count(*) from changes where authorized_via = 'standard' and upper(authorization_ref) = upper($1)`, el.Key).Scan(&v.Used); err != nil {
		return nil, err
	}
	return v, nil
}

// Get restituisce un modello per chiave o id.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ModelView, error) {
	if err := s.ensure(ctx, tx, actor); err != nil {
		return nil, err
	}
	id, err := ResolveModel(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, id)
}

// List elenca i modelli (anche scaduti e revocati), dal più recente. Mette a posto la scadenza dei modelli
// approvati la cui data è passata.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]ModelView, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if err := s.ensure(ctx, tx, actor); err != nil {
		return nil, err
	}
	if err := s.ExpireDue(ctx, tx, actor); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where t.key = $1 and e.deleted_at is null and not e.is_draft order by e.number desc`, TypeKey)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []ModelView{}
	for _, id := range ids {
		v, err := s.view(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

// ExpireDue porta in «Scaduto» i modelli approvati la cui scadenza è passata.
func (s *Service) ExpireDue(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	rows, err := tx.Query(ctx, `select e.id::text from ext_change_model x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and o.category = 'done' and x.valid_until < $1::date`, s.now().Format(time.DateOnly))
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, Permissions: []string{"*"}}
	for _, id := range ids {
		if _, err := s.eng.Transition(ctx, tx, sys, id, "Scaduto", "Scadenza del modello superata.", engine.TransitionOpts{System: true}); err != nil {
			return err
		}
	}
	return nil
}

// CreateInput crea un modello in bozza.
type CreateInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	DefinitionInput
}

// Create scrive un modello in bozza (element.write). Lo si manda in approvazione con la transizione «Chiedi
// l'approvazione del CAB».
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CreateInput) (*ModelView, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := s.ensure(ctx, tx, actor); err != nil {
		return nil, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: in.Title, BodyText: in.Description, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into ext_change_model (tenant_id, element_id) values (app_tenant(), $1)`, el.ID); err != nil {
		return nil, err
	}
	if err := s.writeDefinition(ctx, tx, actor, el.ID, in.DefinitionInput); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := s.audited(ctx, tx, actor, "change_model.create", el.ID, map[string]any{"key": el.Key}); err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, el.ID)
}

// Update modifica la definizione. Un modello approvato non si modifica: perderebbe l'approvazione del CAB
// senza che nessuno la rifaccia; per cambiarlo si riapre come bozza.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DefinitionInput) (*ModelView, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	id, err := ResolveModel(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "todo" {
		return nil, engine.InvalidParams("validation.cab.model_locked", "state", map[string]any{"state": el.State},
			"il modello è in «%s»: la definizione si cambia solo in bozza (riaprilo come bozza e il CAB lo approva di nuovo)", el.State)
	}
	if err := s.writeDefinition(ctx, tx, actor, id, in); err != nil {
		return nil, err
	}
	if err := s.audited(ctx, tx, actor, "change_model.update", id, map[string]any{"key": el.Key}); err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, id)
}
