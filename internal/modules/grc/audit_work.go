package grc

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Spazio dell'auditor, parte 2: richieste di evidenza, commenti in linea e rilievi. Ognuno avvisa
// la controparte con le notifiche di piattaforma (tipo «audit», sul controllo).

// controlInfo: chiave, titolo e responsabile di un controllo.
func controlInfo(ctx context.Context, tx pgx.Tx, id string) (key, title, owner string, err error) {
	row, err := grcsql.New(tx).ControlInfo(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", engine.ErrNotFound
	}
	return sqlval.Deref(row.Ref), row.Title, row.Owner, err
}

// auditNotice è il contenuto delle notifiche dell'audit: gli eventi usano sottoinsiemi diversi
// dei campi, quelli vuoti non si scrivono. La scadenza è un puntatore perché una richiesta senza
// scadenza la porta comunque, vuota.
type auditNotice struct {
	Event    string  `json:"event"`
	Title    string  `json:"title,omitempty"`
	Due      *string `json:"due,omitempty"`
	Request  string  `json:"request,omitempty"`
	Severity string  `json:"severity,omitempty"`
	Finding  string  `json:"finding,omitempty"`
}

func (s *Service) notifyAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, controlID string, members []string, payload auditNotice) error {
	var to []string
	for _, m := range members {
		if m != "" && m != actor.MemberID {
			to = append(to, m)
		}
	}
	if len(to) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindAudit, ElementID: controlID, ActorID: actor.MemberID, Members: to}, payload)
	return err
}

// canRespond: il responsabile del controllo o chi amministra la conformità.
func canRespond(actor engine.Actor, owner string) bool {
	return actor.Has(PermAdmin) || (owner != "" && owner == actor.MemberID)
}

// evidenceRef risolve un'evidenza per chiave o id.
func (s *Service) evidenceRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	el, err := s.eng.Get(ctx, tx, sysActor, ref)
	if err != nil {
		return "", engine.InvalidCode("validation.audit.evidence_not_found", "evidence", "evidenza inesistente")
	}
	if el.TypeKey != EvidenceType {
		return "", engine.InvalidCode("validation.audit.evidence_not_found", "evidence", "evidenza inesistente")
	}
	return el.ID, nil
}

// ---------------------------------------------------------------------------
// Richieste di evidenza

// Request è una richiesta di evidenza dell'auditor al responsabile del controllo.
type Request struct {
	ID          string     `json:"id"`
	Engagement  string     `json:"engagement"`
	Control     Brief      `json:"control"`
	Evidence    *Brief     `json:"evidence"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Due         string     `json:"due"`
	Overdue     bool       `json:"overdue"`
	AssigneeID  string     `json:"assignee_id"`
	Assignee    string     `json:"assignee"`
	Status      string     `json:"status"`
	Response    string     `json:"response"`
	ResponseURL string     `json:"response_url"`
	ResponseEv  *Brief     `json:"response_evidence"`
	RequestedBy string     `json:"requested_by"`
	RequestedAt time.Time  `json:"requested_at"`
	AnsweredBy  string     `json:"answered_by"`
	AnsweredAt  *time.Time `json:"answered_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	CanAnswer   bool       `json:"can_answer"`
	CanClose    bool       `json:"can_close"`
}

// RequestInput apre una richiesta (Assignee vuoto = il responsabile del controllo).
type RequestInput struct {
	Control  string `json:"control"`
	Evidence string `json:"evidence"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Due      string `json:"due"`
	Assignee string `json:"assignee"`
}

// requestFilter sceglie le richieste da leggere: i campi vuoti non filtrano.
type requestFilter struct {
	id, engagement, control, assignee, otherThanAssignee string
	onlyOpen                                             bool
}

func (s *Service) requests(ctx context.Context, tx pgx.Tx, actor engine.Actor, f requestFilter) ([]Request, error) {
	rows, err := grcsql.New(tx).ListRequests(ctx, grcsql.ListRequestsParams{ID: sqlval.OptionalString(f.id), EngagementID: sqlval.OptionalString(f.engagement),
		ControlID: sqlval.OptionalString(f.control), AssigneeID: sqlval.OptionalString(f.assignee), OtherThanAssignee: sqlval.OptionalString(f.otherThanAssignee),
		OnlyOpen: f.onlyOpen})
	if err != nil {
		return nil, err
	}
	out := make([]Request, 0, len(rows))
	for _, r := range rows {
		q := Request{ID: r.ID, Engagement: r.EngagementID, Control: Brief{ID: r.ControlID, Key: sqlval.Deref(r.ControlKey), Title: r.ControlTitle},
			Title: r.Title, Body: r.Body, AssigneeID: r.AssigneeID, Assignee: r.Assignee, Status: r.Status, Response: r.Response,
			ResponseURL: r.ResponseUrl, RequestedBy: r.RequestedBy, RequestedAt: r.RequestedAt, AnsweredBy: r.AnsweredBy,
			AnsweredAt: r.AnsweredAt, ClosedAt: r.ClosedAt}
		if r.EvidenceID != nil {
			q.Evidence = &Brief{ID: *r.EvidenceID, Key: r.EvidenceKey, Title: r.EvidenceTitle}
		}
		if r.ResponseEvidenceID != nil {
			q.ResponseEv = &Brief{ID: *r.ResponseEvidenceID, Key: r.ResponseEvidenceKey, Title: r.ResponseEvidenceTitle}
		}
		if r.DueDate != nil {
			q.Due = r.DueDate.Format(time.DateOnly)
			q.Overdue = q.Status == "open" && r.DueDate.Before(time.Now().Truncate(24*time.Hour))
		}
		q.CanAnswer = q.Status == "open" && (canRespond(actor, r.Owner) || (q.AssigneeID != "" && q.AssigneeID == actor.MemberID))
		q.CanClose = actor.Has(PermAudit) && q.Status != "closed"
		out = append(out, q)
	}
	return out, nil
}

// CreateRequest apre una richiesta di evidenza al responsabile del controllo.
func (s *Service) CreateRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string, in RequestInput) (*Request, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, engID, true)
	if err != nil {
		return nil, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(in.Title) > 200 || len(in.Body) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	cid, err := s.inScope(ctx, tx, e, in.Control)
	if err != nil {
		return nil, err
	}
	var due *time.Time
	if due, err = parseDay("due", in.Due); err != nil {
		return nil, err
	}
	key, _, owner, err := controlInfo(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	assignee := owner
	if in.Assignee != "" {
		assignee = in.Assignee
	}
	if assignee == "" {
		return nil, engine.InvalidCode("validation.audit.no_assignee", "assignee", "il controllo non ha un responsabile: indica a chi chiedere")
	}
	var evID *string
	if in.Evidence != "" {
		id, err := s.evidenceRef(ctx, tx, in.Evidence)
		if err != nil {
			return nil, err
		}
		evID = &id
	}
	id, err := grcsql.New(tx).InsertRequest(ctx, grcsql.InsertRequestParams{EngagementID: engID, ControlID: cid, EvidenceID: evID, Title: in.Title,
		Body: strings.TrimSpace(in.Body), DueDate: due, AssigneeID: &assignee, RequestedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "assignee", "membro inesistente")
		}
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.request.create", "grc_audit_request", id, map[string]any{"engagement": engID, "control": key, "title": in.Title, "due": in.Due}); err != nil {
		return nil, err
	}
	if err := s.notifyAudit(ctx, tx, actor, cid, []string{assignee}, auditNotice{Event: "request_opened", Title: in.Title, Due: &in.Due, Request: id}); err != nil {
		return nil, err
	}
	return s.oneRequest(ctx, tx, actor, id)
}

func (s *Service) oneRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Request, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	l, err := s.requests(ctx, tx, actor, requestFilter{id: id})
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, engine.ErrNotFound
	}
	return &l[0], nil
}

// AnswerInput è la risposta del responsabile: un testo, un link e/o un'evidenza già caricata.
type AnswerInput struct {
	Response string `json:"response"`
	URL      string `json:"url"`
	Evidence string `json:"evidence"`
}

// AnswerRequest risponde a una richiesta (il destinatario, il responsabile o la compliance).
func (s *Service) AnswerRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in AnswerInput) (*Request, error) {
	q, err := s.oneRequest(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	var owner string
	if _, _, owner, err = controlInfo(ctx, tx, q.Control.ID); err != nil {
		return nil, err
	}
	if !canRespond(actor, owner) && !(q.AssigneeID != "" && q.AssigneeID == actor.MemberID) {
		return nil, engine.ErrForbidden
	}
	if q.Status != "open" {
		return nil, engine.InvalidCode("validation.audit.request_not_open", "request", "la richiesta non è più aperta")
	}
	in.Response, in.URL = strings.TrimSpace(in.Response), strings.TrimSpace(in.URL)
	if len(in.Response) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "response", "risposta troppo lunga")
	}
	if in.URL != "" {
		if err := checkURL(in.URL); err != nil {
			return nil, err
		}
	}
	var evID *string
	if in.Evidence != "" {
		eid, err := s.evidenceRef(ctx, tx, in.Evidence)
		if err != nil {
			return nil, err
		}
		evID = &eid
	}
	if in.Response == "" && in.URL == "" && evID == nil {
		return nil, engine.InvalidCode("validation.audit.response_required", "response", "scrivi la risposta o indica un link o un'evidenza")
	}
	q2 := grcsql.New(tx)
	if err := q2.AnswerRequest(ctx, grcsql.AnswerRequestParams{ID: id, Response: in.Response, ResponseUrl: sqlval.OptionalString(in.URL),
		ResponseEvidenceID: evID, AnsweredBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.request.answer", "grc_audit_request", id, map[string]any{"control": q.Control.Key}); err != nil {
		return nil, err
	}
	requester, _ := q2.RequestRequester(ctx, id)
	if err := s.notifyAudit(ctx, tx, actor, q.Control.ID, []string{requester}, auditNotice{Event: "request_answered", Title: q.Title, Request: id}); err != nil {
		return nil, err
	}
	return s.oneRequest(ctx, tx, actor, id)
}

// CloseRequest chiude la richiesta (l'auditor ha ricevuto quanto chiedeva, o rinuncia).
func (s *Service) CloseRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Request, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	q, err := s.oneRequest(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if q.Status == "closed" {
		return nil, engine.InvalidCode("validation.audit.request_not_open", "request", "la richiesta è già chiusa")
	}
	if err := grcsql.New(tx).CloseRequestRow(ctx, id); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.request.close", "grc_audit_request", id, map[string]any{"control": q.Control.Key}); err != nil {
		return nil, err
	}
	if err := s.notifyAudit(ctx, tx, actor, q.Control.ID, []string{q.AssigneeID}, auditNotice{Event: "request_closed", Title: q.Title, Request: id}); err != nil {
		return nil, err
	}
	return s.oneRequest(ctx, tx, actor, id)
}

// MyRequests sono le richieste aperte rivolte all'attore.
func (s *Service) MyRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Request, error) {
	if actor.MemberID == "" {
		return []Request{}, nil
	}
	return s.requests(ctx, tx, actor, requestFilter{assignee: actor.MemberID, onlyOpen: true})
}

// ---------------------------------------------------------------------------
// Commenti in linea

// AuditComment è un commento sul controllo o su una sua evidenza.
type AuditComment struct {
	ID        string    `json:"id"`
	Evidence  *Brief    `json:"evidence"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
}

// CommentInput è un commento (Evidence facoltativa, Engagement facoltativo).
type CommentInput struct {
	Body       string `json:"body"`
	Evidence   string `json:"evidence"`
	Engagement string `json:"engagement"`
}

func (s *Service) comments(ctx context.Context, tx pgx.Tx, controlID string) ([]AuditComment, error) {
	rows, err := grcsql.New(tx).ListAuditComments(ctx, controlID)
	if err != nil {
		return nil, err
	}
	out := make([]AuditComment, 0, len(rows))
	for _, r := range rows {
		c := AuditComment{ID: r.ID, Body: r.Body, Author: r.Author, AuthorID: r.AuthorID, CreatedAt: r.CreatedAt}
		if r.EvidenceID != nil {
			c.Evidence = &Brief{ID: *r.EvidenceID, Key: r.EvidenceKey, Title: r.EvidenceTitle}
		}
		out = append(out, c)
	}
	return out, nil
}

// AddComment scrive un commento sul controllo: l'auditor, il responsabile o la compliance.
func (s *Service) AddComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CommentInput) ([]AuditComment, error) {
	cid, err := s.controlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	key, _, owner, err := controlInfo(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	if !actor.Has(PermAudit) && !canRespond(actor, owner) {
		return nil, engine.ErrForbidden
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" {
		return nil, engine.InvalidCode("validation.required", "body", "scrivi il commento")
	}
	if len(in.Body) > 4000 {
		return nil, engine.InvalidCode("validation.too_long", "body", "commento troppo lungo")
	}
	var evID, engID *string
	if in.Evidence != "" {
		id, err := s.evidenceRef(ctx, tx, in.Evidence)
		if err != nil {
			return nil, err
		}
		evID = &id
	}
	if in.Engagement != "" {
		if _, err := s.requireEngagement(ctx, tx, in.Engagement, false); err != nil {
			return nil, err
		}
		engID = &in.Engagement
	}
	q := grcsql.New(tx)
	id, err := q.InsertAuditComment(ctx, grcsql.InsertAuditCommentParams{ControlID: cid, EvidenceID: evID, EngagementID: engID, Body: in.Body,
		AuthorID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.comment", "grc_audit_comment", id, map[string]any{"control": key}); err != nil {
		return nil, err
	}
	// Avvisa l'altra parte: il responsabile se scrive l'auditor, altrimenti chi ha già scritto o chiesto sul controllo.
	to := []string{}
	if actor.Has(PermAudit) {
		to = append(to, owner)
	} else {
		prev, err := q.AuditCommentRecipients(ctx, &cid)
		if err != nil {
			return nil, err
		}
		to = append(to, prev...)
	}
	if err := s.notifyAudit(ctx, tx, actor, cid, to, auditNotice{Event: "comment"}); err != nil {
		return nil, err
	}
	return s.comments(ctx, tx, cid)
}

// ---------------------------------------------------------------------------
// Rilievi

// Finding è un rilievo dell'auditor su un controllo.
type Finding struct {
	ID          string     `json:"id"`
	Engagement  string     `json:"engagement"`
	Control     Brief      `json:"control"`
	Severity    string     `json:"severity"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"` // open | plan_proposed | closed
	ActionPlan  string     `json:"action_plan"`
	ActionDue   string     `json:"action_due"`
	PlanBy      string     `json:"plan_by"`
	PlanAt      *time.Time `json:"plan_at"`
	ClosureNote string     `json:"closure_note"`
	OpenedBy    string     `json:"opened_by"`
	OpenedAt    time.Time  `json:"opened_at"`
	ClosedBy    string     `json:"closed_by"`
	ClosedAt    *time.Time `json:"closed_at"`
	CanPlan     bool       `json:"can_plan"`
	CanClose    bool       `json:"can_close"`
}

// FindingInput apre un rilievo.
type FindingInput struct {
	Control     string `json:"control"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// findingFilter sceglie i rilievi da leggere: i campi vuoti non filtrano.
type findingFilter struct{ id, engagement, control string }

func (s *Service) findings(ctx context.Context, tx pgx.Tx, actor engine.Actor, flt findingFilter) ([]Finding, error) {
	rows, err := grcsql.New(tx).ListFindings(ctx, grcsql.ListFindingsParams{ID: sqlval.OptionalString(flt.id),
		EngagementID: sqlval.OptionalString(flt.engagement), ControlID: sqlval.OptionalString(flt.control)})
	if err != nil {
		return nil, err
	}
	out := make([]Finding, 0, len(rows))
	for _, r := range rows {
		f := Finding{ID: r.ID, Engagement: r.EngagementID, Control: Brief{ID: r.ControlID, Key: sqlval.Deref(r.ControlKey), Title: r.ControlTitle},
			Severity: r.Severity, Title: r.Title, Description: r.Description, Status: r.Status, ActionPlan: r.ActionPlan, PlanBy: r.PlanBy,
			PlanAt: r.PlanAt, ClosureNote: r.ClosureNote, OpenedBy: r.OpenedBy, OpenedAt: r.OpenedAt, ClosedBy: r.ClosedBy, ClosedAt: r.ClosedAt}
		if r.ActionDue != nil {
			f.ActionDue = r.ActionDue.Format(time.DateOnly)
		}
		f.CanPlan = f.Status != "closed" && canRespond(actor, r.Owner)
		f.CanClose = f.Status != "closed" && actor.Has(PermAudit)
		out = append(out, f)
	}
	return out, nil
}

func (s *Service) oneFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Finding, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	l, err := s.findings(ctx, tx, actor, findingFilter{id: id})
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, engine.ErrNotFound
	}
	return &l[0], nil
}

// OpenFinding apre un rilievo su un controllo del perimetro.
func (s *Service) OpenFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string, in FindingInput) (*Finding, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, engID, true)
	if err != nil {
		return nil, err
	}
	switch in.Severity {
	case "low", "medium", "high", "critical":
	default:
		return nil, engine.InvalidCode("validation.audit.severity_invalid", "severity", "gravità non ammessa (low, medium, high, critical)")
	}
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(in.Title) > 200 || len(in.Description) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	cid, err := s.inScope(ctx, tx, e, in.Control)
	if err != nil {
		return nil, err
	}
	_, _, owner, err := controlInfo(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	id, err := grcsql.New(tx).InsertFinding(ctx, grcsql.InsertFindingParams{EngagementID: engID, ControlID: cid, Severity: in.Severity, Title: in.Title,
		Description: in.Description, OpenedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.finding.open", "grc_audit_finding", id, map[string]any{"engagement": engID, "control": in.Control, "severity": in.Severity, "title": in.Title}); err != nil {
		return nil, err
	}
	if err := s.notifyAudit(ctx, tx, actor, cid, []string{owner}, auditNotice{Event: "finding_opened", Title: in.Title, Severity: in.Severity, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// PlanInput è il piano d'azione del responsabile.
type PlanInput struct {
	Plan string `json:"action_plan"`
	Due  string `json:"action_due"`
}

// ProposePlan registra il piano d'azione del rilievo (responsabile del controllo o compliance).
func (s *Service) ProposePlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in PlanInput) (*Finding, error) {
	f, err := s.oneFinding(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !f.CanPlan {
		if f.Status == "closed" {
			return nil, engine.InvalidCode("validation.audit.finding_closed", "finding", "il rilievo è già chiuso")
		}
		return nil, engine.ErrForbidden
	}
	in.Plan = strings.TrimSpace(in.Plan)
	if in.Plan == "" {
		return nil, engine.InvalidCode("validation.audit.plan_required", "action_plan", "scrivi il piano d'azione")
	}
	if len(in.Plan) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "action_plan", "piano troppo lungo")
	}
	due, err := parseDay("action_due", in.Due)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	if err := q.ProposeFindingPlan(ctx, grcsql.ProposeFindingPlanParams{ID: id, ActionPlan: in.Plan, ActionDue: due, PlanBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.finding.plan", "grc_audit_finding", id, map[string]any{"control": f.Control.Key, "due": in.Due}); err != nil {
		return nil, err
	}
	opener, _ := q.FindingOpener(ctx, id)
	if err := s.notifyAudit(ctx, tx, actor, f.Control.ID, []string{opener}, auditNotice{Event: "finding_plan", Title: f.Title, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// CloseFinding chiude il rilievo (solo l'auditor), con una nota.
func (s *Service) CloseFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) (*Finding, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	f, err := s.oneFinding(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if f.Status == "closed" {
		return nil, engine.InvalidCode("validation.audit.finding_closed", "finding", "il rilievo è già chiuso")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, engine.InvalidCode("validation.audit.note_required", "note", "scrivi perché chiudi il rilievo")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	q := grcsql.New(tx)
	if err := q.CloseFindingRow(ctx, grcsql.CloseFindingRowParams{ID: id, ClosureNote: note, ClosedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.finding.close", "grc_audit_finding", id, map[string]any{"control": f.Control.Key}); err != nil {
		return nil, err
	}
	_, _, owner, err := controlInfo(ctx, tx, f.Control.ID)
	if err != nil {
		return nil, err
	}
	planner, _ := q.FindingPlanner(ctx, id)
	if err := s.notifyAudit(ctx, tx, actor, f.Control.ID, []string{owner, planner}, auditNotice{Event: "finding_closed", Title: f.Title, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// Findings elenca i rilievi di un incarico.
func (s *Service) Findings(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string) ([]Finding, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(engID) {
		return nil, engine.ErrNotFound
	}
	return s.findings(ctx, tx, actor, findingFilter{engagement: engID})
}

// EngagementRequests elenca le richieste di un incarico.
func (s *Service) EngagementRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string) ([]Request, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(engID) {
		return nil, engine.ErrNotFound
	}
	return s.requests(ctx, tx, actor, requestFilter{engagement: engID})
}

// ---------------------------------------------------------------------------
// Scheda del controllo

// ControlAudit è ciò che l'audit ha scritto sul controllo: richieste, commenti, rilievi e campioni.
type ControlAudit struct {
	Requests []Request      `json:"requests"`
	Comments []AuditComment `json:"comments"`
	Findings []Finding      `json:"findings"`
	Samples  []Sample       `json:"samples"`
	Open     []Engagement   `json:"engagements"` // incarichi aperti che comprendono il controllo (per l'auditor)
	Can      struct {
		Audit   bool `json:"audit"`
		Respond bool `json:"respond"`
	} `json:"can"`
}

// ControlAudit restituisce lo stato dell'audit sul controllo (chi legge la conformità o il responsabile).
func (s *Service) ControlAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ControlAudit, error) {
	cid, err := s.controlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	_, _, owner, err := controlInfo(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	if !CanRead(actor) && !canRespond(actor, owner) {
		return nil, engine.ErrForbidden
	}
	v := &ControlAudit{}
	if v.Requests, err = s.requests(ctx, tx, actor, requestFilter{control: cid}); err != nil {
		return nil, err
	}
	if v.Comments, err = s.comments(ctx, tx, cid); err != nil {
		return nil, err
	}
	if v.Findings, err = s.findings(ctx, tx, actor, findingFilter{control: cid}); err != nil {
		return nil, err
	}
	if v.Samples, err = s.samplesOf(ctx, tx, cid); err != nil {
		return nil, err
	}
	v.Open = []Engagement{}
	if actor.Has(PermAudit) {
		ids, err := grcsql.New(tx).OpenEngagementIDs(ctx)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			e, err := s.oneEngagement(ctx, tx, id, false)
			if err != nil {
				return nil, err
			}
			sc, err := scopeControls(ctx, tx, id, e.Framework)
			if err != nil {
				return nil, err
			}
			for _, c := range sc {
				if c == cid {
					v.Open = append(v.Open, *e)
					break
				}
			}
		}
	}
	v.Can.Audit = actor.Has(PermAudit)
	v.Can.Respond = canRespond(actor, owner)
	return v, nil
}
