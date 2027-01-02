package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

func (s *Service) open(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	policyID, p, err := policyFor(ctx, tx, ev.To, el.TypeID)
	if err != nil {
		return err
	}
	if p == nil {
		return engine.InvalidParams("validation.approval.no_policy_for_stage", "approval", map[string]any{"stage": ev.To}, "nessuna politica di approvazione per la fase %q", ev.To)
	}
	facts := Facts{}
	if fn, ok := s.facts[el.TypeKey]; ok {
		if facts, err = fn(ctx, tx, el); err != nil {
			return err
		}
	}
	if done, err := s.openDecided(ctx, tx, ev, policyID, facts.AmountCents); err != nil || done {
		return err
	}
	rule, ok, err := s.match(ctx, tx, el, p.Rules, facts)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.approval.no_matching_rule", "approval", "nessuna regola della politica si applica a questa richiesta")
	}
	var tg Together
	if s.together != nil && ev.Transition.Approval == "stage_gate" && len(rule.Steps) > 0 {
		if tg, err = s.together(ctx, tx, el); err != nil {
			return err
		}
	}
	reqID, closed, err := s.createReq(ctx, tx, ev.Actor, el, policyID, ev.To, ev.Transition.Approval, facts.AmountCents, rule, tg)
	if err != nil || !closed {
		return err
	}
	// Chiusa subito (tutti gli approvatori hanno già approvato il budget): la richiesta prosegue come dopo
	// un'approvazione normale (single_chain.go).
	return s.finish(ctx, tx, ev.Actor, reqID, el.ID, policyID, ev.Transition.Approval, "approved", tg.Note)
}

// OpenSubject apre una richiesta di approvazione che non nasce da un cambio di stato
// (budget, trasferimenti). La politica è quella attiva con stage = policyStage; la regola
// si sceglie sull'importo indicato (e sul driver della domanda). Restituisce "" se non
// serve approvazione: nessuna politica attiva, oppure la regola scelta non ha passi.
// L'esito arriva alla reazione registrata con OnClose per il soggetto.
func (s *Service) OpenSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, policyStage, label string, amountCents int64) (string, error) {
	policyID, rule, ok, err := s.selectSubject(ctx, tx, el, policyStage, amountCents)
	if err != nil || policyID == "" {
		return "", err
	}
	if !ok {
		return "", engine.InvalidParams("validation.approval.no_rule_for_amount", "approval", map[string]any{"policy": policyStage}, "nessuna regola della politica %q si applica a questo importo", policyStage)
	}
	if len(rule.Steps) == 0 {
		return "", nil
	}
	// Un importo zero (cancelli di fase, change request) non è un importo: la richiesta non lo porta,
	// così nessuno legge «Importo 0 €».
	var amount *int64
	if amountCents != 0 {
		amount = &amountCents
	}
	return s.create(ctx, tx, actor, el, policyID, label, subject, amount, rule)
}

// OpenSubjectRule apre una richiesta con i passi indicati dal chiamante, senza politica:
// per i casi in cui l'approvatore dipende dai dati (es. il responsabile del nodo comune a due
// stanziamenti). Una regola senza passi è un errore, perché qualcuno deve decidere.
func (s *Service) OpenSubjectRule(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, label string, amountCents int64, rule Rule) (string, error) {
	if len(rule.Steps) == 0 {
		return "", engine.InvalidParams("validation.approval.no_approver", "approval", map[string]any{"label": label}, "nessun approvatore per %q", label)
	}
	if subject == "value_review" {
		return s.create(ctx, tx, actor, el, "", label, subject, nil, rule)
	}
	return s.create(ctx, tx, actor, el, "", label, subject, &amountCents, rule)
}

// OpenSubjectWith è come OpenSubject, ma la regola si sceglie sui fatti indicati (per
// esempio il punteggio di rischio di una deroga) invece che su un importo. Restituisce ""
// senza politica attiva; una regola senza passi è un errore, perché qualcuno deve decidere.
func (s *Service) OpenSubjectWith(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element,
	subject, policyStage, label string, f Facts) (string, error) {
	policyID, p, err := policyFor(ctx, tx, policyStage, el.TypeID)
	if err != nil || p == nil {
		return "", err
	}
	rule, ok, err := s.match(ctx, tx, el, p.Rules, f)
	if err != nil {
		return "", err
	}
	if !ok || len(rule.Steps) == 0 {
		return "", engine.InvalidParams("validation.approval.no_approvers_for_case", "approval", map[string]any{"policy": policyStage}, "la politica %q non prevede approvatori per questo caso", policyStage)
	}
	return s.create(ctx, tx, actor, el, policyID, label, subject, f.AmountCents, rule)
}

// looseTitle: il titolo di una richiesta che non riguarda un elemento (un trasferimento tra due aree: «Da → A»).
func looseTitle(el *engine.Element) string {
	if el.ID != "" {
		return ""
	}
	return el.Title
}

// create scrive la richiesta e i suoi passi, risolve gli assegnatari e avvisa i primi.
func (s *Service) create(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, policyID, stage, subject string,
	amount *int64, rule Rule) (string, error) {
	id, _, err := s.createReq(ctx, tx, actor, el, policyID, stage, subject, amount, rule, Together{})
	return id, err
}

// createReq è create con, in più, l'approvazione insieme a un'altra catena (single_chain.go): i passi di chi ha già
// approvato quella catena nascono «saltati» con la nota come commento. Se non ne resta nessuno la richiesta
// nasce approvata, nessuno viene avvisato e restituisce closed; altrimenti prosegue con i passi rimasti.
func (s *Service) createReq(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, policyID, stage, subject string,
	amount *int64, rule Rule, tg Together) (reqID string, closed bool, err error) {
	q := approvalsql.New(tx)
	var version *int32
	if subject == "kb_document" {
		if rule, version, err = controlledDocumentRule(ctx, q, actor, el, rule); err != nil {
			return "", false, err
		}
	}
	if tg.Note == "" {
		if e := checkCoverage(ctx, tx, actor, el, subject, rule); e != nil {
			return "", false, e
		}
	}
	reqID = db.NewID()
	// policy_version: la versione in vigore, così alla chiusura valgono le regole di adesso (policies.go).
	if err := q.InsertRequest(ctx, approvalsql.InsertRequestParams{ID: reqID, ElementID: sqlval.OptionalString(el.ID), PolicyID: sqlval.OptionalString(policyID),
		Stage: stage, Subject: subject, AmountCents: amount, RequestedBy: sqlval.OptionalString(actor.MemberID), Title: looseTitle(el), ControlledVersion: version}); err != nil {
		return "", false, err
	}
	if err := insertRuleSteps(ctx, tx, q, el, reqID, rule); err != nil {
		return "", false, err
	}
	if version != nil && !engine.ActsAsAdmin(actor) {
		if e := checkDocumentSignatures(ctx, tx, reqID); e != nil {
			return "", false, e
		}
	}
	var covered, remaining []string
	if tg.Note != "" {
		if covered, remaining, err = coverSteps(ctx, tx, reqID, tg.RequestID, tg.Note); err != nil {
			return "", false, err
		}
		if len(remaining) == 0 {
			return reqID, true, s.markTogether(ctx, tx, actor, el, reqID, stage, tg.Note, len(rule.Steps))
		}
	}
	if err := activateRequest(ctx, tx, q, actor, reqID, policyID); err != nil {
		return "", false, err
	}
	if err := s.runOpenedHooks(ctx, tx, q, actor, el, reqID); err != nil {
		return "", false, err
	}
	if err := recordOpened(ctx, tx, actor, el, reqID, stage, subject, amount, len(rule.Steps)); err != nil {
		return "", false, err
	}
	if el.ID == "" {
		return reqID, false, nil
	}
	if len(covered) > 0 {
		if err := s.recordPartial(ctx, tx, actor, el.ID, reqID, stage, tg.Note, covered, remaining); err != nil {
			return "", false, err
		}
	}
	// Avvisi dell'organizzazione: «quando si apre un'approvazione, avvisa…» (solo per le richieste di un processo).
	return reqID, false, s.eng.NotifyOrgRules(ctx, tx, actor, el, engine.OrgApprovalOpened, stage)
}

// controlledDocumentRule garantisce che un documento controllato passi sempre da revisione e firma: aggiunge i passi
// che mancano e rifiuta le alternative che li renderebbero facoltativi. Restituisce la versione controllata.
func controlledDocumentRule(ctx context.Context, q *approvalsql.Queries, actor engine.Actor, el *engine.Element, rule Rule) (Rule, *int32, error) {
	strict, err := q.HasControlledDocs(ctx)
	if err != nil {
		return rule, nil, err
	}
	if !strict {
		return rule, nil, nil
	}
	v, e := q.PageVersion(ctx, el.ID)
	if e != nil {
		return rule, nil, e
	}
	version := &v
	var review, sign bool
	for _, step := range rule.Steps {
		for _, a := range step.Approvers {
			if (a.Role == "doc_reviewer" || a.Role == "doc_approver") && step.Mode == ModeAny && len(step.Approvers) > 1 && !engine.ActsAsAdmin(actor) {
				return rule, nil, engine.Invalid("rules", "Per i documenti controllati la revisione e la firma devono essere obbligatorie. Chiedi al responsabile dell’iter di separarle dalle alternative.")
			}
			review = review || a.Role == "doc_reviewer"
			sign = sign || a.Role == "doc_approver"
		}
	}
	if !review {
		rule.Steps = append([]Step{{Approvers: []Approver{{Role: "doc_reviewer"}}}}, rule.Steps...)
	}
	if !sign {
		rule.Steps = append(rule.Steps, Step{Approvers: []Approver{{Role: "doc_approver"}}})
	}
	return rule, version, nil
}

// insertRuleSteps scrive un passo per ogni approvatore della regola, risolvendo organo, gruppo e livello di firma.
func insertRuleSteps(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, el *engine.Element, reqID string, rule Rule) error {
	for i, st := range rule.Steps {
		for _, a := range st.Approvers {
			a, err := deciding(ctx, tx, a)
			if err != nil {
				return err
			}
			bodyID, groupID, level, err := resolveApprover(ctx, tx, q, el, a)
			if err != nil {
				return err
			}
			mode := stepMode(st)
			if err := q.InsertStep(ctx, approvalsql.InsertStepParams{ID: db.NewID(), RequestID: reqID, Ordinal: int16(i + 1),
				MemberID: sqlval.OptionalString(a.Member), BodyID: bodyID, RoleKey: sqlval.OptionalString(a.Role), GroupID: groupID, Mode: &mode,
				Exclusions: st.excluded, Level: sqlval.OptionalString(level.Level), UnitID: sqlval.OptionalString(level.UnitID)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// resolveApprover traduce un approvatore di regola in organo, gruppo e livello di firma, rifiutando
// i riferimenti che lascerebbero la richiesta ferma.
func resolveApprover(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, el *engine.Element, a Approver) (bodyID, groupID *string, level signerLevel, err error) {
	if a.Body != "" {
		// Un organo preciso o, nelle politiche di prima, il primo organo del tipo (bodies.go).
		id, err := resolveBody(ctx, tx, a.Body)
		if err != nil {
			return nil, nil, level, err
		}
		if id == "" {
			if bodyByID(a.Body) {
				return nil, nil, level, engine.InvalidCode("validation.approval.body_gone", "approval",
					"l'organo che deve decidere è archiviato o non c'è più: cambia chi approva in «Chi approva»")
			}
			name := bodyKindName(a.Body)
			return nil, nil, level, engine.InvalidParams("validation.approval.body_not_configured", "approval", map[string]any{"body": name, "body_key": a.Body},
				"nessun organo «%s» configurato: crealo in «Organi e sedute» o cambia chi approva in «Chi approva»", name)
		}
		bodyID = &id
	}
	if a.Group != "" {
		// Un gruppo senza membri attivi lascerebbe la richiesta ferma.
		grp, err := q.GroupActiveMembers(ctx, a.Group)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, level, engine.InvalidCode("validation.approval.group_gone", "approval",
				"il gruppo che deve decidere non c'è più: cambia chi approva in «Chi approva»")
		}
		if err != nil {
			return nil, nil, level, err
		}
		if grp.Active == 0 {
			return nil, nil, level, engine.InvalidParams("validation.approval.group_empty", "approval", map[string]any{"group": grp.Name},
				"il gruppo «%s» non ha membri attivi: aggiungili in «Persone e gruppi» o cambia chi approva in «Chi approva»", grp.Name)
		}
		groupID = &a.Group
	}
	if a.Role != "" {
		var found bool
		if level, found, err = findSignerLevel(ctx, tx, el.ID, a.Role); err != nil {
			return nil, nil, level, err
		} else if !found {
			name, err := roleDisplayName(ctx, tx, a.Role)
			if err != nil {
				return nil, nil, level, err
			}
			// Dice anche dove si rimedia, secondo il tipo di elemento (empty_steps.go).
			return nil, nil, level, roleMissing(el, a.Role, name)
		}
	}
	return bodyID, groupID, level, nil
}

// activateRequest fissa la scadenza, assegna i passi, fa salire quelli bloccati e avvisa i primi approvatori.
func activateRequest(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor, reqID, policyID string) error {
	if err := setDue(ctx, tx, reqID, policyID); err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, reqID); err != nil {
		return err
	}
	if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
		return err
	}
	return notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, 0)
}

// runOpenedHooks avvisa gli ascoltatori dell'apertura quando la richiesta ha organi tra gli approvatori.
func (s *Service) runOpenedHooks(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor, el *engine.Element, reqID string) error {
	if len(s.opened) == 0 || el.ID == "" {
		return nil
	}
	bodies, err := q.RequestBodies(ctx, reqID)
	if err != nil {
		return err
	}
	if len(bodies) > 0 {
		for _, fn := range s.opened {
			if err := fn(ctx, tx, actor, el, reqID, bodies); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordOpened scrive l'apertura nell'attività dell'elemento e nel registro.
func recordOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, reqID, stage, subject string, amount *int64, steps int) error {
	if el.ID != "" {
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "approval", "requested", requestedActivity{RequestID: reqID, Stage: stage, Steps: steps}, nil); err != nil {
			return err
		}
	}
	payload := openPayload{ElementID: sqlval.OptionalString(el.ID), Stage: stage, AmountCents: amount}
	if subject != "stage_gate" {
		payload.Subject = subject
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.open", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}
