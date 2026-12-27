package plan

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/sqlval"
)

// Una richiesta può avere più progetti. Uno solo ne porta budget e interventi (carries_request_scope); gli altri,
// aggiuntivi, ne ereditano testo, finestra e ruoli ma hanno piano e conti propri. Così importi e work package della
// richiesta contano una volta sola.

// CanCreateFromRequest dice se l'attore può far nascere un progetto dalla richiesta: chi la modifica, o chi ha su di lei
// un ruolo che crea progetti.
func CanCreateFromRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element) (bool, error) {
	if engine.WritesOn(actor, req.UnitID, req.SharedWrite) {
		return true, nil
	}
	return engine.HasRoleWith(ctx, tx, req.ID, actor.MemberID, engine.CapCreatesProject)
}

// normalizeAdditional ripulisce la chiave di creazione del progetto aggiuntivo e controlla che sia un UUID.
func (r *RequestRoles) normalizeAdditional() error {
	r.AdditionalKey, r.Title = strings.ToLower(strings.TrimSpace(r.AdditionalKey)), strings.TrimSpace(r.Title)
	if r.AdditionalKey != "" && !engine.IsUUID(r.AdditionalKey) {
		return engine.InvalidCode("validation.projects.additional_project_key", "additional_project_key", "la chiave di creazione deve essere un UUID")
	}
	return nil
}

// reusableProject sceglie tra i progetti già collegati quello da restituire al posto di crearne o collegarne uno; vuoto
// se si può procedere.
func reusableProject(links []changesql.RequestProjectsRow, targetID, additionalKey string) (string, error) {
	live := func(l changesql.RequestProjectsRow) bool { return !l.Cancelled && !l.Deleted }
	if additionalKey != "" {
		alive := false
		for _, l := range links {
			// Un tentativo ripetuto ritrova il suo progetto, qualunque cosa gli sia successa dopo.
			if l.CreationKey == additionalKey {
				return l.ProjectID, nil
			}
			alive = alive || live(l)
		}
		if !alive {
			return "", engine.ErrConflict // «un altro» progetto presuppone il primo
		}
		return "", nil
	}
	for _, l := range links {
		// Verso un progetto indicato conta solo chi porta già budget e interventi: un progetto aggiuntivo non lo impedisce.
		if live(l) && (targetID == "" || l.CarriesRequestScope) {
			return l.ProjectID, nil
		}
	}
	return "", nil
}

// releaseCancelledScope toglie budget e interventi al progetto annullato (o eliminato) che li portava: passano al
// prossimo. Quello annullato tiene il suo piano e resta tra i collegamenti della richiesta. Dice se ha tolto qualcosa.
func (s *Service) releaseCancelledScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string, links []changesql.RequestProjectsRow) (bool, error) {
	for _, l := range links {
		if !l.CarriesRequestScope {
			continue
		}
		if err := changesql.New(tx).UnlinkRequest(ctx, changesql.UnlinkRequestParams{RequestID: requestID, ProjectID: l.ProjectID}); err != nil {
			return false, err
		}
		if l.Deleted {
			return true, nil
		}
		_, err := s.Eng.AddLink(ctx, tx, core.SysActor(actor), requestID, "relates", "", l.ProjectID)
		return err == nil, err
	}
	return false, nil
}

// FromRequestElement crea il progetto di una richiesta approvata, o restituisce quello già nato; il secondo valore dice se è nuovo.
func (s *Service) FromRequestElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, targetID string) (*engine.Element, bool, error) {
	return s.provisionFromRequest(ctx, tx, actor, req, targetID, RequestRoles{})
}

// provisionFromRequest crea o collega il progetto della richiesta; con la chiave di roles ne crea uno aggiuntivo.
func (s *Service) provisionFromRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, targetID string, roles RequestRoles) (*engine.Element, bool, error) {
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"element.read"}}
	q := changesql.New(tx)
	// Il passaggio di fase che crea il progetto e la creazione a mano possono partire insieme: il secondo aspetta il
	// primo e poi rilegge la richiesta.
	if err := q.LockRequest(ctx, req.ID); err != nil {
		return nil, false, err
	}
	req, err := s.Eng.Get(ctx, tx, engine.SystemReader, req.ID)
	if err != nil {
		return nil, false, err
	}
	links, err := q.RequestProjects(ctx, req.ID)
	if err != nil {
		return nil, false, err
	}
	existing, err := reusableProject(links, targetID, roles.AdditionalKey)
	if err != nil {
		return nil, false, err
	}
	if existing != "" {
		el, err := s.Eng.Get(ctx, tx, sys, existing)
		return el, false, err
	}
	ok, err := RequestApproved(ctx, tx, req)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, engine.InvalidCode("validation.projects.request_not_approved", "request", "la richiesta non è ancora approvata: diventa un progetto dopo l'approvazione")
	}
	restart := false
	if roles.AdditionalKey != "" {
		if req.StateCategory == "done" {
			return nil, false, engine.ErrConflict
		}
	} else if restart, err = s.releaseCancelledScope(ctx, tx, actor, req.ID, links); err != nil {
		return nil, false, err
	}
	proj, err := s.linkRequestProject(ctx, tx, actor, sys, req, targetID, roles, restart)
	if err != nil {
		return nil, false, err
	}
	return proj, targetID == "", nil
}

// newRequestProject crea il progetto con testo e finestra della richiesta; quello aggiuntivo può avere un titolo suo.
func (s *Service) newRequestProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, roles RequestRoles) (*engine.Element, error) {
	in := ProjectInput{Title: req.Title, BodyText: req.BodyText}
	if roles.AdditionalKey != "" && roles.Title != "" {
		in.Title = roles.Title
	}
	// Copiamo titolo e testo. Il legame in project_requests da solo non propaga
	// la riservatezza al progetto e ai suoi figli (WP, attività e milestone).
	if req.Confidential {
		in.confidentialParent = req.ID
	}
	// Il progetto resta al reparto che risponde della richiesta: senza, non sarebbe di nessuno.
	unit, err := engine.OwnerUnit(ctx, tx, sqlval.Deref(req.UnitID))
	if err != nil {
		return nil, err
	}
	in.UnitID = unit
	proj, err := s.createProject(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if req.StartAt != nil && req.DueAt != nil {
		if err := changesql.New(tx).SetDates(ctx, changesql.SetDatesParams{ID: proj.ID, StartAt: req.StartAt, DueAt: req.DueAt}); err != nil {
			return nil, err
		}
	}
	return proj, nil
}

// linkRequestProject collega la richiesta al progetto indicato, o a uno nuovo, e gli passa ruoli e, se ne porta il
// perimetro, interventi.
func (s *Service) linkRequestProject(ctx context.Context, tx pgx.Tx, actor, sys engine.Actor, req *engine.Element, targetID string, roles RequestRoles, restart bool) (*engine.Element, error) {
	created, additional := targetID == "", roles.AdditionalKey != ""
	var proj *engine.Element
	var err error
	if created {
		proj, err = s.newRequestProject(ctx, tx, actor, req, roles)
	} else {
		proj, err = s.Eng.Get(ctx, tx, sys, targetID)
	}
	if err != nil {
		return nil, err
	}
	if err := changesql.New(tx).LinkRequest(ctx, changesql.LinkRequestParams{ProjectID: proj.ID, RequestID: req.ID,
		CreationKey: sqlval.OptionalString(roles.AdditionalKey)}); err != nil {
		return nil, err
	}
	if err := inheritProjectRoles(ctx, tx, actor, req.ID, proj.ID); err != nil {
		return nil, err
	}
	if !additional {
		if err := s.impactsToWorkPackages(ctx, tx, actor, proj.ID, req.ID, restart); err != nil {
			return nil, err
		}
	}
	if created {
		if proj, err = s.Eng.StartProcess(ctx, tx, actor, proj); err != nil {
			return nil, err
		}
		if s.AfterCreate != nil {
			if err := s.AfterCreate(ctx, tx, actor, proj); err != nil {
				return nil, err
			}
		}
	}
	return proj, recordProjectTransfer(ctx, tx, actor, req, proj, created, additional)
}
