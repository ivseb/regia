package audit

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/evidence"
	"regia/internal/modules/grc/internal/grcsql"
)

// Correggere un incarico di audit, una richiesta o un rilievo. Sempre con grc.audit e
// finché l'incarico è aperto: un incarico chiuso non si riapre (le conclusioni dell'auditor non si
// riscrivono dopo la chiusura). Un controllo con campioni, esami, richieste o rilievi già
// registrati non si toglie dal perimetro: il lavoro fatto non resterebbe senza casa.

// EngagementUpdate: i campi presenti cambiano. Controls e Apps, se presenti, sostituiscono il perimetro.
type EngagementUpdate struct {
	Title    *string   `json:"title"`
	From     *string   `json:"period_from"`
	To       *string   `json:"period_to"`
	Note     *string   `json:"note"`
	Controls *[]string `json:"controls"`
	Apps     *[]string `json:"apps"`
}

// UpdateEngagement modifica titolo, periodo, controlli, applicazioni e nota di un incarico aperto.
func (s *Service) UpdateEngagement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in EngagementUpdate) (*EngagementDetail, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	changed := []string{}
	title, note, err := engagementTexts(e, in, &changed)
	if err != nil {
		return nil, err
	}
	from, to, err := engagementPeriod(e, in, &changed)
	if err != nil {
		return nil, err
	}
	// Perimetro: prima com'è, poi com'è dopo; ciò che esce non deve avere lavoro registrato.
	before, err := scopeControls(ctx, tx, id, e.Framework)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	if err := q.UpdateEngagementFields(ctx, grcsql.UpdateEngagementFieldsParams{ID: id, Title: title, Note: note, PeriodFrom: from, PeriodTo: to}); err != nil {
		return nil, err
	}
	if err := s.replaceEngagementControls(ctx, tx, q, id, in); err != nil {
		return nil, err
	}
	if err := s.replaceEngagementApps(ctx, tx, q, id, in); err != nil {
		return nil, err
	}
	if err := checkScopeChange(ctx, tx, q, id, e.Framework, in, before, &changed); err != nil {
		return nil, err
	}
	if in.Apps != nil {
		changed = append(changed, "apps")
	}
	if len(changed) == 0 {
		return nil, engine.InvalidCode("validation.audit.nothing_changed", "title", "non è cambiato niente")
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.engagement.update", "grc_audit_engagement", id, map[string]any{"fields": changed}); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// engagementTexts valida titolo e nota nuovi e annota in changed quelli che cambiano davvero.
func engagementTexts(e *Engagement, in EngagementUpdate, changed *[]string) (string, string, error) {
	title, note := e.Title, e.Note
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return "", "", engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 200 {
			return "", "", engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
		}
		if t != title {
			title = t
			*changed = append(*changed, "title")
		}
	}
	if in.Note != nil {
		n := strings.TrimSpace(*in.Note)
		if len(n) > 10000 {
			return "", "", engine.InvalidCode("validation.too_long", "note", "testo troppo lungo")
		}
		if n != note {
			note = n
			*changed = append(*changed, "note")
		}
	}
	return title, note, nil
}

// engagementPeriod calcola il periodo nuovo, rifiuta una fine prima dell'inizio e annota se cambia.
func engagementPeriod(e *Engagement, in EngagementUpdate, changed *[]string) (time.Time, time.Time, error) {
	var err error
	from, _ := time.Parse(time.DateOnly, e.PeriodFrom)
	to, _ := time.Parse(time.DateOnly, e.PeriodTo)
	if in.From != nil {
		if from, err = auditDay("period_from", *in.From); err != nil {
			return from, to, err
		}
	}
	if in.To != nil {
		if to, err = auditDay("period_to", *in.To); err != nil {
			return from, to, err
		}
	}
	if to.Before(from) {
		return from, to, engine.InvalidCode("validation.audit.period_invalid", "period_to", "la fine del periodo precede l'inizio")
	}
	if from.Format(time.DateOnly) != e.PeriodFrom || to.Format(time.DateOnly) != e.PeriodTo {
		*changed = append(*changed, "period")
	}
	return from, to, nil
}

// replaceEngagementControls sostituisce i controlli del perimetro, se la modifica li indica.
func (s *Service) replaceEngagementControls(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, id string, in EngagementUpdate) error {
	if in.Controls == nil {
		return nil
	}
	ids := []string{}
	for _, ref := range *in.Controls {
		cid, err := s.ControlRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if !slices.Contains(ids, cid) {
			ids = append(ids, cid)
		}
	}
	return replaceScope(ctx, q, id, "control", ids)
}

// replaceEngagementApps sostituisce le applicazioni del perimetro, se la modifica le indica.
func (s *Service) replaceEngagementApps(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, id string, in EngagementUpdate) error {
	if in.Apps == nil {
		return nil
	}
	ids := []string{}
	for _, ref := range *in.Apps {
		el, err := s.Eng.Get(ctx, tx, core.SysActor, ref)
		if err != nil || el.TypeKey != core.AppType {
			return engine.ErrNotFound
		}
		if !slices.Contains(ids, el.ID) {
			ids = append(ids, el.ID)
		}
	}
	return replaceScope(ctx, q, id, "application", ids)
}

// checkScopeChange rifiuta di togliere controlli con lavoro registrato e annota se il perimetro dei controlli cambia.
func checkScopeChange(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, id, framework string, in EngagementUpdate, before []string, changed *[]string) error {
	after, err := scopeControls(ctx, tx, id, framework)
	if err != nil {
		return err
	}
	removed := []string{}
	for _, c := range before {
		if !slices.Contains(after, c) {
			removed = append(removed, c)
		}
	}
	if len(removed) > 0 {
		withWork, err := q.CountControlsWithWork(ctx, grcsql.CountControlsWithWorkParams{EngagementID: &id, ControlIds: removed})
		if err != nil {
			return err
		}
		if withWork > 0 {
			// L'errore annulla l'intera modifica: niente cambia a metà.
			return engine.InvalidParams("validation.audit.control_has_work", "controls", map[string]any{"count": withWork},
				"%d controlli hanno già campioni, esami, richieste o rilievi: non si tolgono dall'incarico", withWork)
		}
		*changed = append(*changed, "controls")
	}
	if len(after) != len(before) || len(removed) > 0 || (in.Controls != nil && !slices.Equal(evidence.SortedCopy(before), evidence.SortedCopy(after))) {
		if !slices.Contains(*changed, "controls") {
			*changed = append(*changed, "controls")
		}
	}
	return nil
}

// RequestUpdate: titolo, testo e scadenza di una richiesta ancora aperta.
type RequestUpdate struct {
	Title *string `json:"title"`
	Body  *string `json:"body"`
	Due   *string `json:"due"`
}

// UpdateRequest corregge una richiesta di evidenza non ancora risposta né chiusa.
func (s *Service) UpdateRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RequestUpdate) (*Request, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	q, err := s.oneRequest(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.requireEngagement(ctx, tx, q.Engagement, true); err != nil {
		return nil, err
	}
	if q.Status != "open" {
		return nil, engine.InvalidCode("validation.audit.request_not_open", "request", "la richiesta ha già una risposta o è chiusa: non si modifica")
	}
	title, body, err := requestTexts(q, in)
	if err != nil {
		return nil, err
	}
	due, err := requestDue(q, in)
	if err != nil {
		return nil, err
	}
	if title == q.Title && body == q.Body && ((due == nil && q.Due == "") || (due != nil && due.Format(time.DateOnly) == q.Due)) {
		return nil, engine.InvalidCode("validation.audit.nothing_changed", "title", "non è cambiato niente")
	}
	if err := grcsql.New(tx).UpdateRequestFields(ctx, grcsql.UpdateRequestFieldsParams{ID: id, Title: title, Body: body, DueDate: due}); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.request.update", "grc_audit_request", id, map[string]any{"control": q.Control.Key, "title": title, "due": due}); err != nil {
		return nil, err
	}
	if q.AssigneeID != "" && due != nil && (q.Due == "" || due.Format(time.DateOnly) != q.Due) {
		dueText := due.Format(time.DateOnly)
		if err := s.notifyAudit(ctx, tx, actor, q.Control.ID, []string{q.AssigneeID}, AuditNotice{Event: "request_opened", Title: title, Due: &dueText, Request: id}); err != nil {
			return nil, err
		}
	}
	return s.oneRequest(ctx, tx, actor, id)
}

// requestTexts applica titolo e testo nuovi a quelli della richiesta, con gli stessi limiti di lunghezza.
func requestTexts(q *Request, in RequestUpdate) (string, string, error) {
	title, body := q.Title, q.Body
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return "", "", engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
	}
	if in.Body != nil {
		body = strings.TrimSpace(*in.Body)
	}
	if len(title) > 200 || len(body) > 10000 {
		return "", "", engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	return title, body, nil
}

// requestDue parte dalla scadenza attuale della richiesta e vi applica quella nuova, se indicata.
func requestDue(q *Request, in RequestUpdate) (*time.Time, error) {
	var due *time.Time
	if q.Due != "" {
		d, _ := time.Parse(time.DateOnly, q.Due)
		due = &d
	}
	if in.Due != nil {
		var err error
		if due, err = evidence.ParseDay("due", *in.Due); err != nil {
			return nil, err
		}
	}
	return due, nil
}

// FindingUpdate: titolo, descrizione e gravità di un rilievo non ancora chiuso.
type FindingUpdate struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Severity    *string `json:"severity"`
}

// UpdateFinding corregge un rilievo aperto (o con un piano proposto).
func (s *Service) UpdateFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FindingUpdate) (*Finding, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	f, err := s.oneFinding(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.requireEngagement(ctx, tx, f.Engagement, true); err != nil {
		return nil, err
	}
	if f.Status == "closed" {
		return nil, engine.InvalidCode("validation.audit.finding_closed", "finding", "il rilievo è chiuso: non si modifica")
	}
	title, desc, sev := f.Title, f.Description, f.Severity
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
	}
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
	}
	if in.Severity != nil {
		switch *in.Severity {
		case "low", "medium", "high", "critical":
			sev = *in.Severity
		default:
			return nil, engine.InvalidCode("validation.audit.severity_invalid", "severity", "gravità non ammessa (low, medium, high, critical)")
		}
	}
	if len(title) > 200 || len(desc) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	if title == f.Title && desc == f.Description && sev == f.Severity {
		return nil, engine.InvalidCode("validation.audit.nothing_changed", "title", "non è cambiato niente")
	}
	if err := grcsql.New(tx).UpdateFindingFields(ctx, grcsql.UpdateFindingFieldsParams{ID: id, Title: title, Description: desc, Severity: sev}); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.finding.update", "grc_audit_finding", id, map[string]any{"control": f.Control.Key, "severity": sev, "title": title}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// replaceScope sostituisce gli elementi del perimetro di un tipo con quelli indicati.
func replaceScope(ctx context.Context, q *grcsql.Queries, engagementID, kind string, ids []string) error {
	if err := q.DeleteScopeOutside(ctx, grcsql.DeleteScopeOutsideParams{EngagementID: engagementID, Kind: kind, Keep: ids}); err != nil {
		return err
	}
	return q.InsertScopeList(ctx, grcsql.InsertScopeListParams{EngagementID: engagementID, Kind: kind, ElementIds: ids})
}
