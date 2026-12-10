package change

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// Finestra e piano di rollback compilati dalla scheda del change (verifica di usabilità, L24).
//
// «Dove metto la finestra di giovedì? Chi può farlo?» Il change nato dal rilascio pianificato non si poteva
// compilare, e nessuno diceva a chi spettava. Ora la finestra (inizio e fine con data e ora) e la strategia di
// rollback si scrivono dalla scheda del change, prima di chiedere l'autorizzazione, da chi pianifica i
// rilasci (release manager), da chi ha uno dei ruoli del change, da chi scrive gli elementi e da chi amministra
// l'organizzazione. View.CanEditPlan lo dice e View.PlanWho dice a chi spetta.

// PlanInput sono i campi del piano: solo quelli indicati cambiano. Le date sono RFC 3339 (data e ora).
type PlanInput struct {
	WindowStart *string `json:"window_start"`
	WindowEnd   *string `json:"window_end"`
	Rollback    *string `json:"rollback"`
}

// canEditPlan: la fase e poi chi può. Restituisce anche perché non si può (per dirlo a chi guarda).
func (s *Service) canEditPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, string, error) {
	if el.State != PhaseRegistered {
		return false, "phase", nil
	}
	if devsecops.CanManageReleases(actor) {
		return true, "", nil
	}
	ok, err := s.canWork(ctx, tx, actor, el)
	if err != nil || ok {
		return ok, "", err
	}
	return false, "role", nil
}

// planWho: chi compila il piano, per nome: change manager, poi i responsabili; senza nessuno, vuoto.
func (s *Service) planWho(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct coalesce(m.display_name, g.name) from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any($2)
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where sh.element_id = $1 and coalesce(m.display_name, g.name) is not null order by 1 limit 6`,
		elementID, []string{RoleChangeManager, RoleApplicationOwn, RoleOperationsOwn})
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// SetPlan scrive finestra e strategia di rollback del change e restituisce la scheda aggiornata.
func (s *Service) SetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PlanInput) (*View, error) {
	el, _, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ok, why, err := s.canEditPlan(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		if why == "phase" {
			return nil, engine.InvalidCode("validation.change.plan_closed", "state",
				"finestra e piano si scrivono finché il change è «Registrato»: ora è «%s»", el.State)
		}
		return nil, engine.ErrForbidden
	}
	fields := map[string]any{}
	times := map[string]time.Time{}
	for k, v := range map[string]*string{FieldWindowStart: in.WindowStart, FieldWindowEnd: in.WindowEnd} {
		if v == nil {
			continue
		}
		val := strings.TrimSpace(*v)
		if val == "" {
			fields[k], times[k] = nil, time.Time{}
			continue
		}
		t, err := time.Parse(time.RFC3339, val)
		if err != nil {
			return nil, engine.InvalidCode("validation.change.window", k, "data e ora non valide: indica giorno e ora")
		}
		fields[k], times[k] = val, t
	}
	// Inizio e fine devono stare in ordine, anche se se ne cambia una sola.
	start, end := fieldTime(el, FieldWindowStart, times), fieldTime(el, FieldWindowEnd, times)
	if !start.IsZero() && !end.IsZero() && !end.After(start) {
		return nil, engine.InvalidCode("validation.change.window_order", FieldWindowEnd, "la fine della finestra deve venire dopo l'inizio")
	}
	if in.Rollback != nil {
		rb := strings.TrimSpace(*in.Rollback)
		if len([]rune(rb)) > 4000 {
			return nil, engine.TooLong("rollback", 4000, "la strategia di rollback è troppo lunga (al massimo 4000 caratteri)")
		}
		if rb == "" {
			fields[FieldRollback] = nil
		} else {
			fields[FieldRollback] = rb
		}
	}
	if len(fields) > 0 {
		// Chi può compilare il piano lo fa a suo nome: il permesso l'abbiamo già verificato qui sopra.
		as := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"*"}}
		if _, err := s.eng.Update(ctx, tx, as, el.ID, engine.UpdateInput{Version: el.Version, Fields: fields}); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
}

// fieldTime è l'istante del campo: quello appena indicato, altrimenti quello già scritto (zero se manca).
func fieldTime(el *engine.Element, key string, set map[string]time.Time) time.Time {
	if t, ok := set[key]; ok {
		return t
	}
	if v, _ := el.Fields[key].(string); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Time{}
}
