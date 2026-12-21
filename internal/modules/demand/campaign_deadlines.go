package demand

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/planningsql"
)

// Stato di una scadenza.
const (
	DeadlineUpcoming = "upcoming" // non ancora passata
	DeadlineMet      = "met"      // passata, senza richieste incomplete
	DeadlineLate     = "late"     // passata, con richieste ancora incomplete
)

// Deadline è la scadenza di una fase per un gruppo o un sottogruppo (valore nullo = tutti).
type Deadline struct {
	ID            string  `json:"id"`
	PhaseKey      string  `json:"phase_key"`
	PhaseLabel    string  `json:"phase_label"`
	Group         *string `json:"group_value"`
	GroupLabel    string  `json:"group_label"`
	Subgroup      *string `json:"subgroup_value"`
	SubgroupLabel string  `json:"subgroup_label"`
	DueOn         string  `json:"due_on"`
	Note          string  `json:"note"`
	Status        string  `json:"status"`
	// Incomplete: le richieste del gruppo ancora incomplete per la fase (in Bozza nella raccolta, senza stima nelle stime).
	Incomplete int `json:"incomplete"`
	DaysLate   int `json:"days_late"`
}

// DeadlineInput: la scadenza di una fase per un gruppo. Se esiste già per lo stesso gruppo, si aggiorna.
type DeadlineInput struct {
	PhaseKey      string  `json:"phase_key"`
	GroupValue    *string `json:"group_value"`
	SubgroupValue *string `json:"subgroup_value"`
	DueOn         string  `json:"due_on"`
	Note          string  `json:"note"`
}

// incomplete dice se la richiesta è incompleta per la fase.
// states sono gli stati del processo delle richieste: «incompleta» è la richiesta ancora nella fase con
// significato «bozza».
func incomplete(phaseKey string, r campRequest, states []engine.State) bool {
	switch phaseKey {
	case PhaseCollect:
		return engine.MeaningOf(states, r.State) == engine.MeaningDraft
	case PhaseEstimate:
		return r.EstimateHigh == nil
	}
	return false
}

func inScope(d Deadline, r campRequest) bool {
	return (d.Group == nil || sameVal(d.Group, r.Group)) && (d.Subgroup == nil || sameVal(d.Subgroup, r.Subgroup))
}

func blank(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

// deadlines legge le scadenze della campagna con lo stato calcolato a oggi.
func (c *Campaigns) deadlines(ctx context.Context, tx pgx.Tx, x *Campaign, reqs []campRequest, lab map[string]string, today string) ([]Deadline, error) {
	rows, err := planningsql.New(tx).ListDeadlines(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Deadline, len(rows))
	for i, row := range rows {
		out[i] = Deadline{
			ID: row.ID, PhaseKey: row.PhaseKey, PhaseLabel: row.PhaseLabel, Group: row.GroupValue,
			Subgroup: row.SubgroupValue, DueOn: row.DueOn, Note: row.Note,
		}
	}
	var missing []string
	for _, d := range out {
		for _, v := range []*string{d.Group, d.Subgroup} {
			if v != nil {
				if _, ok := lab[*v]; !ok {
					missing = append(missing, *v)
				}
			}
		}
	}
	if len(missing) > 0 {
		more, err := labelsOf(ctx, tx, missing)
		if err != nil {
			return nil, err
		}
		for k, v := range more {
			lab[k] = v
		}
	}
	var states []engine.State
	if t, err := engine.LoadType(ctx, tx, TypeKey); err == nil {
		states = t.States
	}
	td, _ := time.Parse("2006-01-02", today)
	for i := range out {
		d := &out[i]
		if d.Group != nil {
			d.GroupLabel = lab[*d.Group]
		}
		if d.Subgroup != nil {
			d.SubgroupLabel = lab[*d.Subgroup]
		}
		for _, r := range reqs {
			if inScope(*d, r) && incomplete(d.PhaseKey, r, states) {
				d.Incomplete++
			}
		}
		switch due, _ := time.Parse("2006-01-02", d.DueOn); {
		case d.DueOn >= today:
			d.Status = DeadlineUpcoming
		case d.Incomplete > 0:
			d.Status, d.DaysLate = DeadlineLate, int(td.Sub(due).Hours()/24)
		default:
			d.Status = DeadlineMet
		}
	}
	return out, nil
}

// SetDeadline fissa (o cambia) la scadenza di una fase per un gruppo.
func (c *Campaigns) SetDeadline(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DeadlineInput) (*Deadline, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if x.Status == CampaignClosed {
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si modifica più")
	}
	if _, err := parseDay("due_on", in.DueOn); err != nil {
		return nil, err
	}
	q := planningsql.New(tx)
	ok, err := q.HasPhase(ctx, planningsql.HasPhaseParams{CampaignID: id, Key: in.PhaseKey})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.InvalidParams("validation.campagna.phase_unknown", "phase_key", map[string]any{"phase": in.PhaseKey}, "la fase «%s» non esiste nella campagna", in.PhaseKey)
	}
	g, s := blank(in.GroupValue), blank(in.SubgroupValue)
	if g, err = groupKey(ctx, tx, x.GroupField, g); err != nil {
		return nil, err
	}
	if s, err = groupKey(ctx, tx, x.SubgroupField, s); err != nil {
		return nil, err
	}
	if g == nil && s != nil {
		return nil, engine.InvalidCode("validation.campagna.subgroup_without_group", "subgroup_value", "per un sottogruppo serve anche il gruppo")
	}
	if len(in.Note) > 500 {
		return nil, engine.InvalidCode("validation.too_long", "note", "la nota è troppo lunga")
	}
	did, err := saveDeadline(ctx, q, planningsql.InsertDeadlineParams{
		CampaignID: id, PhaseKey: in.PhaseKey, GroupValue: g, SubgroupValue: s,
		DueOn: in.DueOn, Note: strings.TrimSpace(in.Note),
	})
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"phase": in.PhaseKey, "due_on": in.DueOn}
	if g != nil {
		payload["group"] = *g
	}
	if s != nil {
		payload["subgroup"] = *s
	}
	if err := audited(ctx, tx, actor, "demand.campaign.deadline", id, payload); err != nil {
		return nil, err
	}
	cen, err := c.Census(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	for _, d := range cen.Deadlines {
		if d.ID == did {
			return &d, nil
		}
	}
	return nil, engine.ErrNotFound
}

func saveDeadline(ctx context.Context, q *planningsql.Queries, in planningsql.InsertDeadlineParams) (string, error) {
	id, err := q.FindDeadline(ctx, planningsql.FindDeadlineParams{
		CampaignID: in.CampaignID, PhaseKey: in.PhaseKey, GroupValue: in.GroupValue, SubgroupValue: in.SubgroupValue,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return q.InsertDeadline(ctx, in)
	}
	if err != nil {
		return "", err
	}
	old, err := q.DeadlineDate(ctx, id)
	if err != nil {
		return "", err
	}
	if err := q.UpdateDeadline(ctx, planningsql.UpdateDeadlineParams{ID: id, DueOn: in.DueOn, Note: in.Note}); err != nil {
		return "", err
	}
	// Spostata la data, i solleciti si riarmano: quelli già inviati valevano per la data precedente.
	if old != in.DueOn {
		err = q.DeleteReminders(ctx, id)
	}
	return id, err
}

// DeleteDeadline toglie una scadenza.
func (c *Campaigns) DeleteDeadline(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, deadlineID string) error {
	if err := c.requireManage(actor); err != nil {
		return err
	}
	if !uuidShaped(deadlineID) {
		return engine.ErrNotFound
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if x.Status == CampaignClosed {
		return engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si modifica più")
	}
	removed, err := planningsql.New(tx).DeleteDeadline(ctx, planningsql.DeleteDeadlineParams{ID: deadlineID, CampaignID: id})
	if err != nil {
		return err
	}
	if removed == 0 {
		return engine.ErrNotFound
	}
	return audited(ctx, tx, actor, "demand.campaign.deadline", id, map[string]any{"removed": deadlineID})
}
