package grc

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	t, err := parseDay(field, s)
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
		cid, err := s.controlRef(ctx, tx, ref)
		if err != nil {
			return nil, err
		}
		if err := q.InsertAuditScope(ctx, grcsql.InsertAuditScopeParams{EngagementID: id, ElementID: cid, Kind: "control"}); err != nil {
			return nil, err
		}
	}
	for _, ref := range in.Apps {
		el, err := s.eng.Get(ctx, tx, sysActor, ref)
		if err != nil {
			return nil, err
		}
		if el.TypeKey != AppType {
			return nil, engine.ErrNotFound
		}
		if err := q.InsertAuditScope(ctx, grcsql.InsertAuditScopeParams{EngagementID: id, ElementID: el.ID, Kind: "application"}); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "grc.audit.engagement.create", "grc_audit_engagement", id, map[string]any{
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
	if !uuidRe.MatchString(id) {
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
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return s.loadEngagements(ctx, tx, "", true)
}

// EngagementDetail restituisce l'incarico con i controlli del perimetro e lo stato dell'esame.
func (s *Service) EngagementDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*EngagementDetail, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(id) {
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
	if err := audited(ctx, tx, actor, "grc.audit.engagement.close", "grc_audit_engagement", id, nil); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// inScope trova il controllo e verifica che stia nel perimetro dell'incarico.
func (s *Service) inScope(ctx context.Context, tx pgx.Tx, e *Engagement, ref string) (string, error) {
	cid, err := s.controlRef(ctx, tx, ref)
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
	if err := audited(ctx, tx, actor, "grc.audit.control.review", "grc_audit_engagement", id, map[string]any{"control": ref, "conclusion": conclusion}); err != nil {
		return nil, err
	}
	return s.EngagementDetail(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------
// Campionamento

// SampleItem è un elemento del campione con l'esito dell'auditor.
type SampleItem struct {
	Position   int        `json:"position"`
	Evidence   Brief      `json:"evidence"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	ValidFrom  string     `json:"valid_from"`
	ValidUntil string     `json:"valid_until"`
	URL        string     `json:"url"`
	Outcome    string     `json:"outcome"`
	Note       string     `json:"note"`
	AssessedBy string     `json:"assessed_by"`
	AssessedAt *time.Time `json:"assessed_at"`
}

// Sample è un campione di evidenze di un controllo.
type Sample struct {
	ID         string       `json:"id"`
	Engagement string       `json:"engagement"`
	Control    Brief        `json:"control"`
	Seed       int64        `json:"seed"`
	Size       int          `json:"size"`
	Population int          `json:"population"`
	DrawnBy    string       `json:"drawn_by"`
	DrawnAt    time.Time    `json:"drawn_at"`
	PeriodFrom string       `json:"period_from"`
	PeriodTo   string       `json:"period_to"`
	Items      []SampleItem `json:"items"`
}

// DrawInput chiede un campione di Size evidenze del controllo; Seed vuoto = a caso, registrato.
type DrawInput struct {
	Control string `json:"control"`
	Size    int    `json:"size"`
	Seed    *int64 `json:"seed"`
}

// populationIDs sono le evidenze del controllo con validità nel periodo (e, se l'incarico ha
// applicazioni, di quelle applicazioni o dell'intero tenant), in ordine stabile.
func populationIDs(ctx context.Context, tx pgx.Tx, e *Engagement, controlID string) ([]string, error) {
	apps := make([]string, 0, len(e.Apps))
	for _, a := range e.Apps {
		apps = append(apps, a.ID)
	}
	// Il periodo dell'incarico è già stato validato come data.
	from, _ := time.Parse(time.DateOnly, e.PeriodFrom)
	to, _ := time.Parse(time.DateOnly, e.PeriodTo)
	return grcsql.New(tx).SamplePopulation(ctx, grcsql.SamplePopulationParams{ControlID: controlID, PeriodTo: to, PeriodFrom: &from, Apps: apps})
}

// pick estrae size elementi con il seme: stesso seme e stessa popolazione, stesso campione.
func pick(ids []string, size int, seed int64) []string {
	r := mrand.New(mrand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	perm := r.Perm(len(ids))
	if size > len(ids) {
		size = len(ids)
	}
	out := make([]string, 0, size)
	for _, i := range perm[:size] {
		out = append(out, ids[i])
	}
	return out
}

// DrawSample estrae e registra un campione di evidenze del controllo nel periodo dell'incarico.
func (s *Service) DrawSample(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DrawInput) (*Sample, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if in.Size < 1 || in.Size > 200 {
		return nil, engine.InvalidCode("validation.audit.sample_size_invalid", "size", "la dimensione del campione va da 1 a 200")
	}
	cid, err := s.inScope(ctx, tx, e, in.Control)
	if err != nil {
		return nil, err
	}
	pop, err := populationIDs(ctx, tx, e, cid)
	if err != nil {
		return nil, err
	}
	if len(pop) == 0 {
		return nil, engine.InvalidCode("validation.audit.sample_empty", "control", "il controllo non ha evidenze nel periodo da campionare")
	}
	var seed int64
	if in.Seed != nil {
		seed = *in.Seed
	} else {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		seed = int64(binary.BigEndian.Uint64(b[:]) >> 12) // intero modesto, facile da riscrivere
	}
	chosen := pick(pop, in.Size, seed)
	q := grcsql.New(tx)
	sid, err := q.InsertSample(ctx, grcsql.InsertSampleParams{EngagementID: id, ControlID: cid, Seed: seed, Size: int32(len(chosen)),
		Population: int32(len(pop)), DrawnBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	for i, ev := range chosen {
		if err := q.InsertSampleItem(ctx, grcsql.InsertSampleItemParams{SampleID: sid, Position: int32(i + 1), EvidenceID: ev}); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "grc.audit.sample.draw", "grc_audit_sample", sid, map[string]any{
		"engagement": id, "control": in.Control, "seed": seed, "size": len(chosen), "population": len(pop)}); err != nil {
		return nil, err
	}
	return s.sampleView(ctx, tx, sid)
}

func (s *Service) sampleView(ctx context.Context, tx pgx.Tx, sid string) (*Sample, error) {
	q := grcsql.New(tx)
	h, err := q.SampleHeader(ctx, sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sm := &Sample{ID: h.ID, Engagement: h.EngagementID, Control: Brief{ID: h.ControlID, Key: sqlval.Deref(h.Ref), Title: h.Title}, Seed: h.Seed,
		Size: int(h.Size), Population: int(h.Population), DrawnBy: h.DrawnBy, DrawnAt: h.DrawnAt,
		PeriodFrom: h.PeriodFrom.Format(time.DateOnly), PeriodTo: h.PeriodTo.Format(time.DateOnly), Items: []SampleItem{}}
	rows, err := q.SampleItems(ctx, sid)
	if err != nil {
		return nil, err
	}
	for _, it := range rows {
		x := SampleItem{Position: int(it.Position), Evidence: Brief{ID: it.ID, Key: sqlval.Deref(it.Ref), Title: it.Title}, Kind: it.Kind, Status: it.Status,
			ValidFrom: it.ValidFrom.Format(time.DateOnly), URL: it.Url, Outcome: it.Outcome, Note: it.Note, AssessedBy: it.AssessedBy, AssessedAt: it.AssessedAt}
		if it.ValidUntil != nil {
			x.ValidUntil = it.ValidUntil.Format(time.DateOnly)
		}
		sm.Items = append(sm.Items, x)
	}
	return sm, nil
}

// Sample restituisce un campione.
func (s *Service) Sample(ctx context.Context, tx pgx.Tx, actor engine.Actor, sid string) (*Sample, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(sid) {
		return nil, engine.ErrNotFound
	}
	return s.sampleView(ctx, tx, sid)
}

// AssessSampleItem segna un elemento del campione: conforme, non conforme o da chiarire.
func (s *Service) AssessSampleItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, sid string, pos int, outcome, note string) (*Sample, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	if outcome != "compliant" && outcome != "non_compliant" && outcome != "to_clarify" && outcome != "pending" {
		return nil, engine.InvalidCode("validation.audit.outcome_invalid", "outcome", "esito non ammesso (compliant, non_compliant, to_clarify)")
	}
	note = strings.TrimSpace(note)
	if len(note) > 4000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	if outcome != "compliant" && outcome != "pending" && note == "" {
		return nil, engine.InvalidCode("validation.audit.note_required", "note", "scrivi perché non è conforme o cosa va chiarito")
	}
	if !uuidRe.MatchString(sid) {
		return nil, engine.ErrNotFound
	}
	q := grcsql.New(tx)
	eng, err := q.SampleEngagementID(ctx, sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.requireEngagement(ctx, tx, eng, true); err != nil {
		return nil, err
	}
	position, err := sqlval.Int32(pos)
	if err != nil {
		return nil, err
	}
	changed, err := q.AssessSampleItem(ctx, grcsql.AssessSampleItemParams{SampleID: sid, Position: position, Outcome: outcome, Note: note,
		AssessedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, engine.ErrNotFound
	}
	if err := audited(ctx, tx, actor, "grc.audit.sample.assess", "grc_audit_sample", sid, map[string]any{"position": pos, "outcome": outcome}); err != nil {
		return nil, err
	}
	return s.sampleView(ctx, tx, sid)
}

// Samples elenca i campioni di un controllo (di un incarico, se indicato).
func (s *Service) samplesOf(ctx context.Context, tx pgx.Tx, controlID string) ([]Sample, error) {
	ids, err := grcsql.New(tx).ControlSampleIDs(ctx, controlID)
	if err != nil {
		return nil, err
	}
	out := []Sample{}
	for _, id := range ids {
		sm, err := s.sampleView(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *sm)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Pacchetto dell'incarico

// WriteEngagementPack scrive il pacchetto per l'audit sul perimetro e sul periodo dell'incarico, con
// campioni, richieste e rilievi.
func (s *Service) WriteEngagementPack(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, w io.Writer, files FileSource) (string, error) {
	if err := requireRead(actor); err != nil {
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
	b.WriteString(bom + "controllo;campione;seme;popolazione;posizione;evidenza;titolo;esito;nota;valutata da\n")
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
	b.WriteString(bom + "controllo;richiesta;scadenza;stato;a;risposta;link\n")
	reqs, err := q.PackRequestRows(ctx, id)
	if err != nil {
		return "", err
	}
	for _, r := range reqs {
		fmt.Fprintf(&b, "%s-%s;%s;%s;%s;%s;%s;%s\n", r.SpaceKey, r.Number, csvText(r.Title), r.Due, r.Status, csvText(r.Assignee), csvText(r.Response), r.ResponseUrl)
	}
	extra["richieste.csv"] = []byte(b.String())
	b.Reset()
	b.WriteString(bom + "controllo;gravità;rilievo;stato;piano d'azione;scadenza del piano;nota di chiusura\n")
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
	if err := audited(ctx, tx, actor, "grc.audit.engagement.pack", "grc_audit_engagement", id, map[string]any{"controls": len(ids)}); err != nil {
		return "", err
	}
	return fw, nil
}

func csvText(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", ";", ",").Replace(s)
	return s
}
