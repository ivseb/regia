package demand

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/modules/governance"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Candidate è una richiesta viva che si può portare nella campagna.
type Candidate struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
	// Campaign: il titolo della campagna di cui fa parte oggi, se ne ha una (la si sposta).
	Campaign   *string `json:"campaign"`
	Group      *string `json:"group"`
	GroupLabel string  `json:"group_label"`
}

// Candidates elenca le richieste vive che non sono in questa campagna: quelle senza campagna dell'esercizio (per
// esempio in triage) e quelle di un'altra campagna non chiusa, che si possono spostare.
func (c *Campaigns) Candidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]Candidate, error) {
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	rows, err := campaignsql.New(tx).ListCandidates(ctx, campaignsql.ListCandidatesParams{
		CampaignID: id, FiscalYearID: x.FiscalYearID, GroupField: sqlval.Deref(x.GroupField),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, len(rows))
	var vals []string
	for i, r := range rows {
		out[i] = Candidate{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, Campaign: r.Campaign, Group: r.GroupValue}
		if r.GroupValue != nil {
			vals = append(vals, *r.GroupValue)
		}
	}
	lab, err := labelsOf(ctx, tx, vals)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Group != nil {
			out[i].GroupLabel = lab[*out[i].Group]
		}
	}
	return out, nil
}

// AddRequests porta nella campagna le richieste indicate (chiavi o identificativi); con all, tutte le candidate.
// Restituisce quante ne sono entrate.
func (c *Campaigns) AddRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, refs []string, all bool) (int, error) {
	if err := c.requireManage(actor); err != nil {
		return 0, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return 0, err
	}
	if x.Status == CampaignClosed {
		return 0, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si modifica più")
	}
	var ids []string
	if all {
		cands, err := c.Candidates(ctx, tx, actor, id)
		if err != nil {
			return 0, err
		}
		for _, k := range cands {
			if k.Campaign == nil {
				ids = append(ids, k.ID)
			}
		}
	}
	for _, r := range refs {
		el, err := c.eng.Get(ctx, tx, actor, strings.TrimSpace(r))
		if err != nil {
			return 0, err
		}
		if el.TypeKey != TypeKey {
			return 0, engine.InvalidParams("validation.campagna.not_a_request", "refs", map[string]any{"key": el.Key}, "%s non è una richiesta", el.Key)
		}
		ids = append(ids, el.ID)
	}
	count, err := campaignsql.New(tx).AddRequests(ctx, campaignsql.AddRequestsParams{CampaignID: id, ElementIds: ids})
	if err != nil {
		return 0, err
	}
	n := int(count)
	if n > 0 {
		if err := audited(ctx, tx, actor, "demand.campaign.update", id, map[string]any{"requests_added": n}); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// RemoveRequest toglie una richiesta dalla campagna (resta una richiesta del portafoglio).
func (c *Campaigns) RemoveRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string) error {
	if err := c.requireManage(actor); err != nil {
		return err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if x.Status == CampaignClosed {
		return engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si modifica più")
	}
	el, err := c.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	count, err := campaignsql.New(tx).RemoveRequest(ctx, campaignsql.RemoveRequestParams{ElementID: el.ID, CampaignID: id})
	if err != nil {
		return err
	}
	if count == 0 {
		return engine.ErrNotFound
	}
	return audited(ctx, tx, actor, "demand.campaign.update", id, map[string]any{"request_removed": el.Key})
}

// openCampaignFor: la campagna aperta in cui entra una richiesta nuova del portale, con il campo di raggruppamento.
func openCampaignFor(ctx context.Context, tx pgx.Tx) (id string, groupField *string, err error) {
	row, err := campaignsql.New(tx).LatestOpenCampaign(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return row.ID, row.GroupField, err
}

// CampaignPrefill precompila il campo del gruppo di una richiesta che sta nascendo dal portale: se c'è una campagna
// aperta e la persona è stata invitata per un gruppo, il valore entra nei campi (se la persona non ne ha già scelto uno).
// fields è la mappa dei campi che il portale sta per scrivere; si chiama prima di creare la richiesta e restituisce la mappa da usare.
func CampaignPrefill(ctx context.Context, tx pgx.Tx, memberID string, fields map[string]any) (map[string]any, error) {
	if memberID == "" {
		return fields, nil
	}
	id, gf, err := openCampaignFor(ctx, tx)
	if err != nil || id == "" || gf == nil {
		return fields, err
	}
	if v, ok := fields[*gf]; ok && v != nil && v != "" {
		return fields, nil
	}
	q := campaignsql.New(tx)
	g, err := q.InvitedGroup(ctx, campaignsql.InvitedGroupParams{CampaignID: id, MemberID: memberID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fields, nil
		}
		return fields, err
	}
	applies, err := q.AppliesToType(ctx, campaignsql.AppliesToTypeParams{TypeKey: TypeKey, FieldKey: *gf})
	if err != nil {
		return fields, err
	}
	if applies && g != nil {
		if fields == nil {
			fields = map[string]any{}
		}
		fields[*gf] = *g
	}
	return fields, nil
}

// AttachToOpenCampaign mette la richiesta appena nata dal portale nella campagna aperta (se ce n'è una).
func AttachToOpenCampaign(ctx context.Context, tx pgx.Tx, elementID string) error {
	id, _, err := openCampaignFor(ctx, tx)
	if err != nil || id == "" {
		return err
	}
	return campaignsql.New(tx).AttachRequest(ctx, campaignsql.AttachRequestParams{ElementID: elementID, CampaignID: id})
}

// WorkshopInput: a quale seduta e quali richieste portare all'ordine del giorno.
type WorkshopInput struct {
	MeetingID     string  `json:"meeting_id"`
	GroupValue    *string `json:"group_value"`
	SubgroupValue *string `json:"subgroup_value"`
}

// WorkshopResult dice quante richieste sono entrate e quali erano già all'ordine del giorno.
type WorkshopResult struct {
	Added   []string `json:"added"`
	Already []string `json:"already"`
}

// Workshop porta all'ordine del giorno di una seduta le richieste di un gruppo (tutte, se non si indica il gruppo),
// con lo scopo «informazione»: sono i workshop della fase di messa a punto. La Design Authority li valuta con un tipo
// di valutazione sulla richiesta, che è configurazione.
func (c *Campaigns) Workshop(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in WorkshopInput) (*WorkshopResult, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !uuidShaped(in.MeetingID) {
		return nil, engine.InvalidCode("validation.campagna.meeting_required", "meeting_id", "scegli la seduta")
	}
	reqs, err := c.requestsOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	g, s := blank(in.GroupValue), blank(in.SubgroupValue)
	if g, err = groupKey(ctx, tx, x.GroupField, g); err != nil {
		return nil, err
	}
	if s, err = groupKey(ctx, tx, x.SubgroupField, s); err != nil {
		return nil, err
	}
	out := &WorkshopResult{Added: []string{}, Already: []string{}}
	for _, r := range reqs {
		if (g != nil && !sameVal(g, r.Group)) || (s != nil && !sameVal(s, r.Subgroup)) {
			continue
		}
		present, err := campaignsql.New(tx).MeetingHasRequest(ctx, campaignsql.MeetingHasRequestParams{MeetingID: in.MeetingID, ElementID: r.ID})
		if err != nil {
			return nil, err
		}
		if present {
			out.Already = append(out.Already, r.Key)
			continue
		}
		if _, err := c.gov.AddItemFor(ctx, tx, actor, in.MeetingID, r.ID, governance.PurposeInfo); err != nil {
			return nil, err
		}
		out.Added = append(out.Added, r.Key)
	}
	if len(out.Added) > 0 {
		if err := audit.Append(ctx, tx, audit.Event{Action: "demand.campaign.update", EntityType: "demand_campaign", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"workshop_meeting": in.MeetingID, "requests": len(out.Added)}}); err != nil {
			return nil, err
		}
	}
	return out, nil
}
