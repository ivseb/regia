package grc

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Correggere un incarico di audit, una richiesta o un rilievo (C20). Sempre con grc.audit e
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
	title, note := e.Title, e.Note
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 200 {
			return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
		}
		if t != title {
			title = t
			changed = append(changed, "title")
		}
	}
	if in.Note != nil {
		n := strings.TrimSpace(*in.Note)
		if len(n) > 10000 {
			return nil, engine.InvalidCode("validation.too_long", "note", "testo troppo lungo")
		}
		if n != note {
			note = n
			changed = append(changed, "note")
		}
	}
	from, _ := time.Parse(time.DateOnly, e.PeriodFrom)
	to, _ := time.Parse(time.DateOnly, e.PeriodTo)
	if in.From != nil {
		if from, err = auditDay("period_from", *in.From); err != nil {
			return nil, err
		}
	}
	if in.To != nil {
		if to, err = auditDay("period_to", *in.To); err != nil {
			return nil, err
		}
	}
	if to.Before(from) {
		return nil, engine.InvalidCode("validation.audit.period_invalid", "period_to", "la fine del periodo precede l'inizio")
	}
	if from.Format(time.DateOnly) != e.PeriodFrom || to.Format(time.DateOnly) != e.PeriodTo {
		changed = append(changed, "period")
	}
	// Perimetro: prima com'è, poi com'è dopo; ciò che esce non deve avere lavoro registrato.
	before, err := scopeControls(ctx, tx, id, e.Framework)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update grc_audit_engagements set title = $2, note = $3, period_from = $4, period_to = $5 where id = $1`, id, title, note, from, to); err != nil {
		return nil, err
	}
	if in.Controls != nil {
		ids := []string{}
		for _, ref := range *in.Controls {
			cid, err := s.controlRef(ctx, tx, ref)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(ids, cid) {
				ids = append(ids, cid)
			}
		}
		if _, err := tx.Exec(ctx, `delete from grc_audit_scope where engagement_id = $1 and kind = 'control' and not (element_id::text = any($2))`, id, ids); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into grc_audit_scope (tenant_id, engagement_id, element_id, kind)
			select app_tenant(), $1, c, 'control' from unnest($2::uuid[]) c on conflict do nothing`, id, ids); err != nil {
			return nil, err
		}
	}
	if in.Apps != nil {
		ids := []string{}
		for _, ref := range *in.Apps {
			el, err := s.eng.Get(ctx, tx, sysActor, ref)
			if err != nil || el.TypeKey != AppType {
				return nil, engine.ErrNotFound
			}
			if !slices.Contains(ids, el.ID) {
				ids = append(ids, el.ID)
			}
		}
		if _, err := tx.Exec(ctx, `delete from grc_audit_scope where engagement_id = $1 and kind = 'application' and not (element_id::text = any($2))`, id, ids); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into grc_audit_scope (tenant_id, engagement_id, element_id, kind)
			select app_tenant(), $1, c, 'application' from unnest($2::uuid[]) c on conflict do nothing`, id, ids); err != nil {
			return nil, err
		}
	}
	after, err := scopeControls(ctx, tx, id, e.Framework)
	if err != nil {
		return nil, err
	}
	removed := []string{}
	for _, c := range before {
		if !slices.Contains(after, c) {
			removed = append(removed, c)
		}
	}
	if len(removed) > 0 {
		var withWork int
		if err := tx.QueryRow(ctx, `select count(*) from unnest($2::uuid[]) c where
			exists (select 1 from grc_audit_reviews where engagement_id = $1 and control_element_id = c)
			or exists (select 1 from grc_audit_samples where engagement_id = $1 and control_element_id = c)
			or exists (select 1 from grc_audit_requests where engagement_id = $1 and control_element_id = c)
			or exists (select 1 from grc_audit_findings where engagement_id = $1 and control_element_id = c)`, id, removed).Scan(&withWork); err != nil {
			return nil, err
		}
		if withWork > 0 {
			// L'errore annulla l'intera modifica: niente cambia a metà.
			return nil, engine.InvalidParams("validation.audit.control_has_work", "controls", map[string]any{"count": withWork},
				"%d controlli hanno già campioni, esami, richieste o rilievi: non si tolgono dall'incarico", withWork)
		}
		changed = append(changed, "controls")
	}
	if len(after) != len(before) || len(removed) > 0 || (in.Controls != nil && !slices.Equal(sortedCopy(before), sortedCopy(after))) {
		if !slices.Contains(changed, "controls") {
			changed = append(changed, "controls")
		}
	}
	if in.Apps != nil {
		changed = append(changed, "apps")
	}
	if len(changed) == 0 {
		return nil, engine.InvalidCode("validation.audit.nothing_changed", "title", "non è cambiato niente")
	}
	if err := audited(ctx, tx, actor, "grc.audit.engagement.update", "grc_audit_engagement", id, map[string]any{"fields": changed}); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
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
	title, body := q.Title, q.Body
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
	}
	if in.Body != nil {
		body = strings.TrimSpace(*in.Body)
	}
	if len(title) > 200 || len(body) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	var due *time.Time
	if q.Due != "" {
		d, _ := time.Parse(time.DateOnly, q.Due)
		due = &d
	}
	if in.Due != nil {
		if due, err = parseDay("due", *in.Due); err != nil {
			return nil, err
		}
	}
	if title == q.Title && body == q.Body && ((due == nil && q.Due == "") || (due != nil && due.Format(time.DateOnly) == q.Due)) {
		return nil, engine.InvalidCode("validation.audit.nothing_changed", "title", "non è cambiato niente")
	}
	if _, err := tx.Exec(ctx, `update grc_audit_requests set title = $2, body = $3, due_date = $4 where id = $1`, id, title, body, due); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.request.update", "grc_audit_request", id, map[string]any{"control": q.Control.Key, "title": title, "due": due}); err != nil {
		return nil, err
	}
	if q.AssigneeID != "" && due != nil && (q.Due == "" || due.Format(time.DateOnly) != q.Due) {
		if err := s.notifyAudit(ctx, tx, actor, q.Control.ID, []string{q.AssigneeID}, map[string]any{"event": "request_opened", "title": title, "due": due.Format(time.DateOnly), "request": id}); err != nil {
			return nil, err
		}
	}
	return s.oneRequest(ctx, tx, actor, id)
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
	if _, err := tx.Exec(ctx, `update grc_audit_findings set title = $2, description = $3, severity = $4 where id = $1`, id, title, desc, sev); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.audit.finding.update", "grc_audit_finding", id, map[string]any{"control": f.Control.Key, "severity": sev, "title": title}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}
