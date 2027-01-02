package reviews

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// open apre una valutazione del tipo per la richiesta o per un impatto. Con byRule una
// valutazione già esistente (aperta o conclusa) fa saltare l'apertura (nil, nil); a mano
// si può riaprire solo dopo la conclusione, e la nuova sostituisce la precedente.
func (s *Service) open(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, req, imp *engine.Element, rule string, byRule bool) (*engine.Element, error) {
	q := reviewsql.New(tx)
	prevID, skip, err := s.checkOpenable(ctx, q, typ, req, imp, byRule)
	if err != nil || skip {
		return nil, err
	}
	title, err := reviewTitle(ctx, q, typ, req, imp)
	if err != nil {
		return nil, err
	}
	el, err := s.insertReview(ctx, tx, q, actor, typ, req, imp, rule, title, prevID)
	if err != nil {
		return nil, err
	}
	impRef := ""
	if imp != nil {
		impRef = imp.ID
	}
	ownerMembers, ownerGroups, err := s.assignReviewRoles(ctx, tx, actor, typ, el.ID, req.ID, impRef)
	if err != nil {
		return nil, err
	}
	if err := s.prefillNewReview(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := s.recordReviewOpened(ctx, tx, actor, typ, req, el, rule, impRef, ownerMembers, ownerGroups); err != nil {
		return nil, err
	}
	return el, nil
}

// checkOpenable controlla che il modello sia pubblicato e prende il blocco per tipo e oggetto; restituisce la valutazione che la nuova sostituirà, e skip se un'apertura da regola va saltata.
func (s *Service) checkOpenable(ctx context.Context, q *reviewsql.Queries, typ *ReviewType, req, imp *engine.Element, byRule bool) (prevID string, skip bool, err error) {
	if typ.TemplateIDCu == nil {
		if byRule {
			return "", true, nil
		}
		return "", false, engine.InvalidParams("validation.reviews.template_unpublished", "type", map[string]any{"template": typ.TemplateKey}, "il modello di questionario %q non ha una versione pubblicata", typ.TemplateKey)
	}
	target := req.ID
	if imp != nil {
		target = imp.ID
	}
	// Una sola apertura alla volta per tipo e oggetto (la regola può scattare in parallelo).
	if err := q.AdvisoryLock(ctx, typ.ID+"/"+target); err != nil {
		return "", false, err
	}
	prev, err := q.ActiveReviewOf(ctx, reviewsql.ActiveReviewOfParams{ReviewTypeID: typ.ID, Subject: target})
	prevID = prev.ElementID
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		prevID = ""
	case err != nil:
		return "", false, err
	case byRule:
		return "", true, nil
	case prev.Stage != StageConcluded:
		return "", false, engine.Duplicate("type", "c'è già una valutazione %s aperta", typ.Name)
	}
	return prevID, false, nil
}

// reviewTitle compone il titolo: tipo, applicazione toccata (per impatto o work package) e richiesta o progetto.
func reviewTitle(ctx context.Context, q *reviewsql.Queries, typ *ReviewType, req, imp *engine.Element) (string, error) {
	title := typ.Name + " · " + req.Title
	onProject := req.TypeKey == ProjectType
	if imp != nil && onProject {
		// Work package: il nome dell'applicazione che tocca, altrimenti il suo titolo.
		app, err := q.WorkPackageApplicationTitle(ctx, imp.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		title = typ.Name + " · " + derefOr(app, imp.Title) + " · " + req.Title
	} else if imp != nil {
		app, err := q.ImpactApplicationTitle(ctx, imp.ID)
		if err != nil {
			return "", err
		}
		title = typ.Name + " · " + app + " · " + req.Title
	}
	if len(title) > 500 {
		title = title[:497] + "…"
	}
	return title, nil
}

// insertReview crea l'elemento e la riga della valutazione, e segna come sostituita quella precedente.
func (s *Service) insertReview(ctx context.Context, tx pgx.Tx, q *reviewsql.Queries, actor engine.Actor, typ *ReviewType, req, imp *engine.Element, rule, title, prevID string) (*engine.Element, error) {
	onProject := req.TypeKey == ProjectType
	parent := req.ID
	if imp != nil {
		parent = imp.ID
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, ParentID: parent, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if prevID != "" {
		if err := q.SupersedeReview(ctx, reviewsql.SupersedeReviewParams{ElementID: prevID, SupersededBy: el.ID}); err != nil {
			return nil, err
		}
	}
	in := reviewsql.InsertReviewParams{ElementID: el.ID, ReviewTypeID: typ.ID, UnitID: sqlval.OptionalString(typ.UnitID), TemplateID: *typ.TemplateIDCu,
		Mandatory: typ.Mandatory, OpenedByRule: sqlval.OptionalString(rule), CompileDueOn: s.compileDue(ctx, tx, typ.CompileDays)}
	var impID *string
	if imp != nil {
		impID = &imp.ID
	}
	if onProject {
		in.ProjectID, in.WorkPackageID = &req.ID, impID
	} else {
		in.RequestID, in.ImpactID = &req.ID, impID
	}
	if err := q.InsertReview(ctx, in); err != nil {
		return nil, err
	}
	return el, nil
}

// assignReviewRoles assegna il team (l'unità, se c'è già e se le tocca qualcosa), il suo responsabile, che può annullare
// la valutazione, e chi compila; restituisce chi compila, per gli avvisi.
func (s *Service) assignReviewRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, elID, reqID, impRef string) ([]string, []string, error) {
	waits, err := teamWaits(ctx, tx, typ.Deciders, *typ.TemplateIDCu)
	if err != nil {
		return nil, nil, err
	}
	if !waits {
		if err := setUnitRole(ctx, tx, actor, elID, RoleTeam, typ.UnitID); err != nil {
			return nil, nil, err
		}
	}
	if typ.LeadID != nil {
		if err := setRole(ctx, tx, actor, elID, RoleLead, *typ.LeadID, ""); err != nil {
			return nil, nil, err
		}
	}
	owners, err := ownersFor(ctx, tx, typ.OwnerRoles, impRef, reqID)
	if err != nil {
		return nil, nil, err
	}
	if len(owners) == 0 && actor.MemberID != "" {
		owners = []holder{{member: &actor.MemberID}}
	}
	var ownerMembers, ownerGroups []string
	for _, h := range owners {
		if err := setRole(ctx, tx, actor, elID, RoleOwner, sqlval.Deref(h.member), sqlval.Deref(h.group)); err != nil {
			return nil, nil, err
		}
		ownerMembers, ownerGroups = append(ownerMembers, sqlval.Deref(h.member)), append(ownerGroups, sqlval.Deref(h.group))
	}
	return ownerMembers, ownerGroups, nil
}

// prefillNewReview precompila le risposte dai fatti dell'oggetto valutato e dai dati del dossier (con la fonte, nella pagina).
func (s *Service) prefillNewReview(ctx context.Context, tx pgx.Tx, elID string) error {
	r, err := s.loadReview(ctx, tx, elID, true)
	if err != nil {
		return err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return err
	}
	facts, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return err
	}
	pre := map[string]any{}
	for _, sec := range def.Sections {
		for i := range sec.Questions {
			q := &sec.Questions[i]
			if q.Prefill == "" {
				continue
			}
			if v := q.prefill(facts[strings.ToLower(q.Prefill)]); v != nil {
				pre[q.Key] = v
			}
		}
	}
	// Le domande legate a un dato del dossier prendono il dato dichiarato (con la fonte, nella pagina).
	dossier, err := s.dossierPrefill(ctx, tx, r, def)
	if err != nil {
		return err
	}
	for k, v := range dossier {
		pre[k] = v
	}
	return s.writeAnswers(ctx, tx, engine.Actor{}, r, def, facts, pre, "prefill")
}

// recordReviewOpened scrive l'apertura nella storia della richiesta (e dell'impatto), nel registro e avvisa team e chi compila.
func (s *Service) recordReviewOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, req, el *engine.Element, rule, impRef string, ownerMembers, ownerGroups []string) error {
	payload := struct {
		reviewHead
		Rule string `json:"rule,omitempty"`
	}{reviewHead{Review: el.Key, Type: typ.Name, Team: typ.Unit}, rule}
	for _, id := range []string{req.ID, impRef} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "review", "opened", payload, nil); err != nil {
			return err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.open", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Type    string `json:"type"`
			Request string `json:"request"`
			Rule    string `json:"rule"`
		}{typ.Key, req.Key, rule}); err != nil {
		return err
	}
	teamMembers, err := s.teamToTell(ctx, tx, actor, typ, el)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: el.ID, ActorID: actor.MemberID,
		Groups: ownerGroups, Members: append(teamMembers, ownerMembers...)},
		openedNotice{Event: "opened", Team: typ.Unit, Type: typ.Name})
	return err
}

// teamToTell: chi del team va avvisato dell'apertura.
func (s *Service) teamToTell(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, el *engine.Element) ([]string, error) {
	if waits, err := teamWaits(ctx, tx, typ.Deciders, *typ.TemplateIDCu); err != nil || waits {
		return nil, err
	}
	if typ.UnitID == "" {
		if err := tellAdmins(ctx, tx, actor, el.ID, openedNotice{Event: "unassigned", Team: typ.Unit, Type: typ.Name}); err != nil {
			return nil, err
		}
	}
	return unitMembers(ctx, tx, typ.UnitID)
}

// tellAdmins avvisa chi amministra che la valutazione non ha nessuno che la esamini: può indicare l'unità, o decidere
// lui d'ufficio.
func tellAdmins(ctx context.Context, tx pgx.Tx, actor engine.Actor, reviewID string, notice openedNotice) error {
	admins, err := reviewsql.New(tx).DisputeAdmins(ctx)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: reviewID, ActorID: actor.MemberID, Members: admins}, notice)
	return err
}

// OpenManual apre a mano una valutazione di un tipo sulla richiesta o su un impatto.
// Possono farlo chi ha un ruolo di analisi sulla richiesta (o element.write) e i membri
// del team del tipo.
func (s *Service) OpenManual(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, typeKey, impactRef string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	typ, err := s.reviewType(ctx, tx, typeKey)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("type", "type", "tipo di valutazione inesistente")
	}
	if err != nil {
		return nil, err
	}
	if typ.Archived {
		return nil, engine.InvalidParams("validation.reviews.type_archived", "type", map[string]any{"name": typ.Name}, "il tipo %s è archiviato", typ.Name)
	}
	req, imp, err := s.manualSubject(ctx, tx, actor, el, typ, impactRef)
	if err != nil {
		return nil, err
	}
	if onProjectScope(typ.Scope) != (req.TypeKey == ProjectType) {
		return nil, engine.InvalidParams("validation.reviews.scope_mismatch", "type", map[string]any{"name": typ.Name},
			"il tipo %s non si apre su questo elemento: guarda il suo ambito", typ.Name)
	}
	if imp != nil && req.TypeKey == ProjectType && (imp.TypeKey != WorkPackageType || sqlval.Deref(imp.ParentID) != req.ID) {
		return nil, engine.InvalidCode("validation.reviews.wp_not_of_project", "impact", "il work package non è di questo progetto")
	}
	if imp != nil && req.TypeKey != ProjectType && (imp.TypeKey != ImpactType || sqlval.Deref(imp.ParentID) != req.ID) {
		return nil, engine.InvalidCode("validation.requirements.impact_not_of_request", "impact", "l'impatto non è di questa richiesta")
	}
	ok, err := s.canOpen(ctx, tx, actor, req, typ)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	return s.open(ctx, tx, actor, typ, req, imp, "", false)
}

// manualSubject dice su quale richiesta o progetto, e su quale impatto o work package, si apre a mano la valutazione, secondo l'elemento di partenza e l'ambito del tipo.
func (s *Service) manualSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, typ *ReviewType, impactRef string) (*engine.Element, *engine.Element, error) {
	sys := reader(actor.MemberID)
	var req, imp *engine.Element
	var err error
	switch el.TypeKey {
	case RequestType:
		req = el
		if typ.Scope == "impact" {
			if impactRef == "" {
				return nil, nil, engine.Required("impact", "indica l'impatto da valutare")
			}
			if imp, err = s.eng.Get(ctx, tx, actor, impactRef); err != nil {
				return nil, nil, err
			}
		}
	case ImpactType:
		imp = el
		if req, err = s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID)); err != nil {
			return nil, nil, err
		}
		if typ.Scope == "request" {
			imp = nil
		}
	case ProjectType:
		req = el
		if typ.Scope == ScopeWorkPackage {
			if impactRef == "" {
				return nil, nil, engine.Required("impact", "indica il work package da valutare")
			}
			if imp, err = s.eng.Get(ctx, tx, actor, impactRef); err != nil {
				return nil, nil, err
			}
		}
	case WorkPackageType:
		imp = el
		if req, err = s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID)); err != nil {
			return nil, nil, err
		}
		if typ.Scope == ScopeProject {
			imp = nil
		}
	default:
		return nil, nil, engine.InvalidCode("validation.reviews.element_kind", "element", "le valutazioni si aprono su richieste, impatti, progetti e work package")
	}
	return req, imp, nil
}
