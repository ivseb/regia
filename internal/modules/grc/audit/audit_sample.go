package audit

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	mrand "math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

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
	if err := core.Audited(ctx, tx, actor, "grc.audit.sample.draw", "grc_audit_sample", sid, map[string]any{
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
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.UuidRe.MatchString(sid) {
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
	if !core.UuidRe.MatchString(sid) {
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
	if err := core.Audited(ctx, tx, actor, "grc.audit.sample.assess", "grc_audit_sample", sid, map[string]any{"position": pos, "outcome": outcome}); err != nil {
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
