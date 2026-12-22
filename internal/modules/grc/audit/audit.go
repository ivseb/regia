package audit

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/evidence"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Spazio dell'auditor (docs/development/auditor-space.md): incarichi con perimetro e
// periodo, esame dei controlli, campioni ripetibili, richieste di evidenza, commenti e rilievi
// (audit_work.go). L'auditor (grc.audit) scrive solo queste tabelle: il resto è in sola lettura.

// PermAudit è il permesso dell'auditor.
const PermAudit = "grc.audit"

func requireAudit(a engine.Actor) error {
	if !a.Has(PermAudit) {
		return engine.ErrForbidden
	}
	return nil
}

// brief è un elemento citato: id, chiave e titolo.
type Brief struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Engagement è un incarico di audit con i suoi numeri.
type Engagement struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Framework       string     `json:"framework"`
	PeriodFrom      string     `json:"period_from"`
	PeriodTo        string     `json:"period_to"`
	Status          string     `json:"status"`
	Note            string     `json:"note"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	ClosedAt        *time.Time `json:"closed_at"`
	Apps            []Brief    `json:"apps"`
	Controls        int        `json:"controls"`
	Reviewed        int        `json:"reviewed"`
	OpenRequests    int        `json:"open_requests"`
	OverdueRequests int        `json:"overdue_requests"`
	OpenFindings    int        `json:"open_findings"`
	Samples         int        `json:"samples"`
}

// EngControl è un controllo del perimetro con lo stato dell'esame.
type EngControl struct {
	Brief
	Owner         string `json:"owner"`
	Effectiveness string `json:"effectiveness"`
	Conclusion    string `json:"conclusion"` // vuoto = da esaminare
	Samples       int    `json:"samples"`
	SamplePending int    `json:"sample_pending"`
	OpenRequests  int    `json:"open_requests"`
	OpenFindings  int    `json:"open_findings"`
}

// EngagementDetail è l'incarico con i controlli del perimetro.
type EngagementDetail struct {
	Engagement
	ControlList []EngControl `json:"control_list"`
	Can         struct {
		Audit bool `json:"audit"`
	} `json:"can"`
}

// EngagementInput apre un incarico. Controls e Apps sono chiavi; vuoti = tutto (o la norma).
type EngagementInput struct {
	Title     string   `json:"title"`
	Framework string   `json:"framework"`
	From      string   `json:"period_from"`
	To        string   `json:"period_to"`
	Note      string   `json:"note"`
	Controls  []string `json:"controls"`
	Apps      []string `json:"apps"`
}

func auditDay(field, s string) (time.Time, error) {
	t, err := evidence.ParseDay(field, s)
	if err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, engine.InvalidCode("validation.required", field, "campo obbligatorio")
	}
	return *t, nil
}

// CreateEngagement apre un incarico.
func (s *Service) CreateEngagement(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EngagementInput) (*EngagementDetail, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(in.Title) > 200 || len(in.Note) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	from, err := auditDay("period_from", in.From)
	if err != nil {
		return nil, err
	}
	to, err := auditDay("period_to", in.To)
	if err != nil {
		return nil, err
	}
	if to.Before(from) {
		return nil, engine.InvalidCode("validation.audit.period_invalid", "period_to", "la fine del periodo precede l'inizio")
	}
	if in.Framework != "" {
		ok, err := grcsql.New(tx).FrameworkKeyExists(ctx, in.Framework)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.InvalidCode("validation.audit.framework_unknown", "framework", "normativa sconosciuta")
		}
	}
	q := grcsql.New(tx)
	id, err := q.InsertEngagement(ctx, grcsql.InsertEngagementParams{Title: in.Title, FrameworkKey: sqlval.OptionalString(in.Framework),
		PeriodFrom: from, PeriodTo: to, Note: strings.TrimSpace(in.Note), CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	for _, ref := range in.Controls {
		cid, err := s.ControlRef(ctx, tx, ref)
		if err != nil {
			return nil, err
		}
		if err := q.InsertAuditScope(ctx, grcsql.InsertAuditScopeParams{EngagementID: id, ElementID: cid, Kind: "control"}); err != nil {
			return nil, err
		}
	}
	for _, ref := range in.Apps {
		el, err := s.Eng.Get(ctx, tx, core.SysActor, ref)
		if err != nil {
			return nil, err
		}
		if el.TypeKey != core.AppType {
			return nil, engine.ErrNotFound
		}
		if err := q.InsertAuditScope(ctx, grcsql.InsertAuditScopeParams{EngagementID: id, ElementID: el.ID, Kind: "application"}); err != nil {
			return nil, err
		}
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.engagement.create", "grc_audit_engagement", id, map[string]any{
		"title": in.Title, "framework": in.Framework, "from": in.From, "to": in.To, "controls": len(in.Controls), "apps": len(in.Apps)}); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// scopeControls sono gli id dei controlli del perimetro dell'incarico.
func scopeControls(ctx context.Context, tx pgx.Tx, id, framework string) ([]string, error) {
	q := grcsql.New(tx)
	explicit, err := q.CountExplicitControlScope(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case explicit > 0:
		return q.ExplicitScopeControlIDs(ctx, id)
	case framework != "":
		return q.FrameworkScopeControlIDs(ctx, framework)
	}
	return q.AllControlIDs(ctx)
}

func scopeApps(ctx context.Context, tx pgx.Tx, id string) ([]Brief, error) {
	rows, err := grcsql.New(tx).ScopeApplications(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Brief, len(rows))
	for i, r := range rows {
		out[i] = Brief{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title}
	}
	return out, nil
}

// engagementOf converte la riga dell'incarico; i conteggi si aggiungono a parte.
func engagementOf(r grcsql.ListEngagementsRow) Engagement {
	return Engagement{ID: r.ID, Title: r.Title, Framework: r.Framework, PeriodFrom: r.PeriodFrom.Format(time.DateOnly),
		PeriodTo: r.PeriodTo.Format(time.DateOnly), Status: r.Status, Note: r.Note, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
		ClosedAt: r.ClosedAt, Apps: []Brief{}}
}

// loadEngagement legge un incarico (id vuoto = tutti, aperti per primi); con withCounts aggiunge
// applicazioni e conteggi.
func (s *Service) loadEngagements(ctx context.Context, tx pgx.Tx, id string, withCounts bool) ([]Engagement, error) {
	rows, err := grcsql.New(tx).ListEngagements(ctx, sqlval.OptionalString(id))
	if err != nil {
		return nil, err
	}
	out := make([]Engagement, 0, len(rows))
	for _, row := range rows {
		e := engagementOf(row)
		if withCounts {
			if err := s.engagementCounts(ctx, tx, &e); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Service) engagementCounts(ctx context.Context, tx pgx.Tx, e *Engagement) error {
	var err error
	if e.Apps, err = scopeApps(ctx, tx, e.ID); err != nil {
		return err
	}
	ids, err := scopeControls(ctx, tx, e.ID, e.Framework)
	if err != nil {
		return err
	}
	e.Controls = len(ids)
	c, err := grcsql.New(tx).EngagementCounts(ctx, grcsql.EngagementCountsParams{EngagementID: &e.ID, ControlIds: ids})
	if err != nil {
		return err
	}
	e.Reviewed, e.OpenRequests, e.OverdueRequests, e.OpenFindings, e.Samples = int(c.Reviewed), int(c.OpenRequests), int(c.OverdueRequests), int(c.OpenFindings), int(c.Samples)
	return nil
}

// oneEngagement legge un incarico per id.
func (s *Service) oneEngagement(ctx context.Context, tx pgx.Tx, id string, withCounts bool) (*Engagement, error) {
	l, err := s.loadEngagements(ctx, tx, id, withCounts)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, engine.ErrNotFound
	}
	return &l[0], nil
}

func (s *Service) requireEngagement(ctx context.Context, tx pgx.Tx, id string, open bool) (*Engagement, error) {
	if !core.UuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	e, err := s.oneEngagement(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if open && e.Status != "open" {
		return nil, engine.InvalidCode("validation.audit.engagement_closed", "engagement", "l'incarico è chiuso")
	}
	return e, nil
}

// Engagements elenca gli incarichi (aperti per primi).
func (s *Service) Engagements(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Engagement, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	return s.loadEngagements(ctx, tx, "", true)
}

// EngagementDetail restituisce l'incarico con i controlli del perimetro e lo stato dell'esame.
func (s *Service) EngagementDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*EngagementDetail, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.UuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	e, err := s.oneEngagement(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	ids, err := scopeControls(ctx, tx, id, e.Framework)
	if err != nil {
		return nil, err
	}
	rows, err := grcsql.New(tx).EngagementControls(ctx, grcsql.EngagementControlsParams{EngagementID: id, ControlIds: ids})
	if err != nil {
		return nil, err
	}
	d := &EngagementDetail{Engagement: *e, ControlList: []EngControl{}}
	for _, c := range rows {
		d.ControlList = append(d.ControlList, EngControl{Brief: Brief{ID: c.ID, Key: sqlval.Deref(c.Ref), Title: c.Title}, Owner: c.Owner,
			Effectiveness: c.Effectiveness, Conclusion: c.Conclusion, Samples: int(c.Samples), SamplePending: int(c.SamplePending),
			OpenRequests: int(c.OpenRequests), OpenFindings: int(c.OpenFindings)})
	}
	d.Can.Audit = actor.Has(PermAudit) && e.Status == "open"
	return d, nil
}

// CloseEngagement chiude l'incarico (non si scrivono più campioni, richieste e rilievi nuovi).
func (s *Service) CloseEngagement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*EngagementDetail, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	if _, err := s.requireEngagement(ctx, tx, id, true); err != nil {
		return nil, err
	}
	if err := grcsql.New(tx).CloseEngagement(ctx, id); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.engagement.close", "grc_audit_engagement", id, nil); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// inScope trova il controllo e verifica che stia nel perimetro dell'incarico.
func (s *Service) inScope(ctx context.Context, tx pgx.Tx, e *Engagement, ref string) (string, error) {
	cid, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return "", err
	}
	ids, err := scopeControls(ctx, tx, e.ID, e.Framework)
	if err != nil {
		return "", err
	}
	if !slices.Contains(ids, cid) {
		return "", engine.InvalidCode("validation.audit.control_not_in_scope", "control", "il controllo non è nel perimetro dell'incarico")
	}
	return cid, nil
}

// ReviewControl segna un controllo come esaminato (o da chiarire) nell'incarico.
func (s *Service) ReviewControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref, conclusion, note string) (*EngagementDetail, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if conclusion == "" {
		conclusion = "reviewed"
	}
	if conclusion != "reviewed" && conclusion != "to_clarify" {
		return nil, engine.InvalidCode("validation.audit.conclusion_invalid", "conclusion", "conclusione non ammessa (reviewed, to_clarify)")
	}
	note = strings.TrimSpace(note)
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	cid, err := s.inScope(ctx, tx, e, ref)
	if err != nil {
		return nil, err
	}
	if err := grcsql.New(tx).UpsertAuditReview(ctx, grcsql.UpsertAuditReviewParams{EngagementID: id, ControlID: cid, Conclusion: conclusion, Note: note,
		ReviewedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.control.review", "grc_audit_engagement", id, map[string]any{"control": ref, "conclusion": conclusion}); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------
// Pacchetto dell'incarico

// WriteEngagementPack scrive il pacchetto per l'audit sul perimetro e sul periodo dell'incarico, con
// campioni, richieste e rilievi.
func (s *Service) WriteEngagementPack(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, w io.Writer, files FileSource) (string, error) {
	if err := core.RequireRead(actor); err != nil {
		return "", err
	}
	e, err := s.requireEngagement(ctx, tx, id, false)
	if err != nil {
		return "", err
	}
	ids, err := scopeControls(ctx, tx, id, e.Framework)
	if err != nil {
		return "", err
	}
	ctrl := map[string]bool{}
	for _, c := range ids {
		ctrl[c] = true
	}
	from, _ := time.Parse(time.DateOnly, e.PeriodFrom)
	to, _ := time.Parse(time.DateOnly, e.PeriodTo)
	extra := map[string][]byte{}
	var b strings.Builder
	b.WriteString(catalog.Bom + "controllo;campione;seme;popolazione;posizione;evidenza;titolo;esito;nota;valutata da\n")
	q := grcsql.New(tx)
	sids, err := q.EngagementSampleIDs(ctx, id)
	if err != nil {
		return "", err
	}
	for _, x := range sids {
		sm, err := s.sampleView(ctx, tx, x)
		if err != nil {
			return "", err
		}
		for _, it := range sm.Items {
			fmt.Fprintf(&b, "%s;%s;%d;%d;%d;%s;%s;%s;%s;%s\n", sm.Control.Key, sm.ID[:8], sm.Seed, sm.Population, it.Position,
				it.Evidence.Key, csvText(it.Evidence.Title), it.Outcome, csvText(it.Note), csvText(it.AssessedBy))
		}
	}
	extra["campioni.csv"] = []byte(b.String())
	b.Reset()
	b.WriteString(catalog.Bom + "controllo;richiesta;scadenza;stato;a;risposta;link\n")
	reqs, err := q.PackRequestRows(ctx, id)
	if err != nil {
		return "", err
	}
	for _, r := range reqs {
		fmt.Fprintf(&b, "%s-%s;%s;%s;%s;%s;%s;%s\n", r.SpaceKey, r.Number, csvText(r.Title), r.Due, r.Status, csvText(r.Assignee), csvText(r.Response), r.ResponseUrl)
	}
	extra["richieste.csv"] = []byte(b.String())
	b.Reset()
	b.WriteString(catalog.Bom + "controllo;gravità;rilievo;stato;piano d'azione;scadenza del piano;nota di chiusura\n")
	finds, err := q.PackFindingRows(ctx, id)
	if err != nil {
		return "", err
	}
	for _, f := range finds {
		fmt.Fprintf(&b, "%s;%s;%s;%s;%s;%s;%s\n", sqlval.Deref(f.Ref), f.Severity, csvText(f.Title), f.Status, csvText(f.ActionPlan), f.ActionDue, csvText(f.ClosureNote))
	}
	extra["rilievi.csv"] = []byte(b.String())
	header := fmt.Sprintf("Incarico: %s\nPeriodo: dal %s al %s\nControlli nel perimetro: %d\n", e.Title, e.PeriodFrom, e.PeriodTo, len(ids))
	flt := &packFilter{Controls: ctrl, From: &from, To: &to, Extra: extra, Header: header}
	fw := e.Framework
	if err := s.writeAuditPack(ctx, tx, actor, w, fw, files, flt); err != nil {
		return "", err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.engagement.pack", "grc_audit_engagement", id, map[string]any{"controls": len(ids)}); err != nil {
		return "", err
	}
	return fw, nil
}

func csvText(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", ";", ",").Replace(s)
	return s
}
