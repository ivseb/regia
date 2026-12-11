package change

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
)

// Applicazioni toccate dal change, da gestire dalla scheda (verifica di usabilità, C3): si aggiungono e si
// tolgono finché il change non è chiuso. Prima la relazione «riguarda» nasceva solo alla creazione.

// fasiFinali: il change non si tocca più (chiuso, respinto, annullato, rollback eseguito).
var fasiFinali = []string{PhaseClosed, PhaseRejected, PhaseCancelled, PhaseRolledBack}

// canEditLinks: chi può cambiare le applicazioni toccate. Stesso insieme di chi registra le verifiche
// (scrive gli elementi o ha un ruolo del change), più chi pianifica i rilasci; e solo finché il change è aperto.
func (s *Service) canEditLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if slices.Contains(fasiFinali, el.State) {
		return false, nil
	}
	if devsecops.CanManageReleases(actor) {
		return true, nil
	}
	return s.canWork(ctx, tx, actor, el)
}

// ApplicationsInput: applicazioni da aggiungere e da togliere (chiave, codice o id).
type ApplicationsInput struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// SetApplications aggiunge e toglie le applicazioni toccate dal change e restituisce la scheda aggiornata.
func (s *Service) SetApplications(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ApplicationsInput) (*View, error) {
	el, _, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ok, err := s.canEditLinks(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		if slices.Contains(fasiFinali, el.State) {
			return nil, engine.InvalidCode("validation.change.links_closed", "state",
				"le applicazioni si cambiano finché il change non è chiuso: ora è «%s»", el.State)
		}
		return nil, engine.ErrForbidden
	}
	if len(in.Add)+len(in.Remove) == 0 {
		return nil, engine.Required("add", "indica un'applicazione da aggiungere o da togliere")
	}
	if len(in.Add) > 50 || len(in.Remove) > 50 {
		return nil, engine.InvalidValue("add", "al massimo 50 applicazioni per volta")
	}
	resolveApps := func(refs []string) ([]string, error) {
		ids := []string{}
		for _, r := range refs {
			r = strings.TrimSpace(r)
			if r == "" {
				continue
			}
			a, err := s.eng.Get(ctx, tx, actor, r)
			if err != nil {
				return nil, engine.NotFound("applications", "application", "applicazione %q inesistente", r)
			}
			if a.TypeKey != "application" {
				return nil, engine.InvalidCode("validation.change.application", "applications", "%s non è un'applicazione", a.Key)
			}
			ids = append(ids, a.ID)
		}
		return ids, nil
	}
	add, err := resolveApps(in.Add)
	if err != nil {
		return nil, err
	}
	rem, err := resolveApps(in.Remove)
	if err != nil {
		return nil, err
	}
	if err := s.attachApplications(ctx, tx, el.ID, add); err != nil {
		return nil, err
	}
	removed := int64(0)
	if len(rem) > 0 {
		tag, err := tx.Exec(ctx, `delete from relations r using relation_types rt
			where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $3
			  and r.source_id = $1 and r.target_id::text = any($2)`, el.ID, rem, RelConcerns)
		if err != nil {
			return nil, err
		}
		removed = tag.RowsAffected()
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "devsecops.change.applications", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"added": len(add), "removed": removed, "change": el.Key}}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}
