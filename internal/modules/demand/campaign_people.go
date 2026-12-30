package demand

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/planningsql"
	"regia/internal/platform/sqlval"
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func uuidShaped(s string) bool { return uuidRE.MatchString(s) }

// Invite è una persona invitata al portale per la campagna.
type Invite struct {
	MemberID   string     `json:"member_id"`
	Name       string     `json:"name"`
	Group      *string    `json:"group_value"`
	GroupLabel string     `json:"group_label"`
	InvitedAt  time.Time  `json:"invited_at"`
	RemindedAt *time.Time `json:"reminded_at"`
}

// InviteInput: chi si invita e il gruppo (programma o stream) che rappresenta.
type InviteInput struct {
	MemberID   string  `json:"member_id"`
	GroupValue *string `json:"group_value"`
}

// Detail è la pagina della campagna: la campagna, gli invitati e le scadenze.
type Detail struct {
	*Campaign
	Invites   []Invite   `json:"invites"`
	Deadlines []Deadline `json:"deadlines"`
}

// Detail legge la campagna con gli invitati e le scadenze (con lo stato a oggi).
func (c *Campaigns) Detail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Detail, error) {
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	reqs, err := c.requestsOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	dl, err := c.deadlines(ctx, tx, x, reqs, map[string]string{}, day(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	inv, err := c.invites(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return &Detail{Campaign: x, Invites: inv, Deadlines: dl}, nil
}

func (c *Campaigns) invites(ctx context.Context, tx pgx.Tx, id string) ([]Invite, error) {
	rows, err := planningsql.New(tx).ListInvites(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Invite, len(rows))
	for i, row := range rows {
		out[i] = Invite{
			MemberID: row.MemberID, Name: row.DisplayName, Group: row.GroupValue, GroupLabel: row.GroupLabel,
			InvitedAt: row.InvitedAt, RemindedAt: row.RemindedAt,
		}
	}
	return out, nil
}

// Invite invita una persona al portale per la campagna. Se la campagna è aperta l'avviso parte subito, altrimenti
// all'apertura. Invitare di nuovo la stessa persona cambia il gruppo.
func (c *Campaigns) Invite(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in InviteInput) (*Invite, error) {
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
	if !uuidShaped(in.MemberID) {
		return nil, engine.InvalidCode("validation.member_not_found", "member_id", "la persona non esiste")
	}
	q := planningsql.New(tx)
	ok, err := q.IsActiveMember(ctx, in.MemberID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.InvalidCode("validation.member_not_found", "member_id", "la persona non esiste o non è attiva")
	}
	g, err := groupKey(ctx, tx, x.GroupField, blank(in.GroupValue))
	if err != nil {
		return nil, err
	}
	existed, err := q.HasInvite(ctx, planningsql.HasInviteParams{CampaignID: id, MemberID: in.MemberID})
	if err != nil {
		return nil, err
	}
	if err := q.UpsertInvite(ctx, planningsql.UpsertInviteParams{
		CampaignID: id, MemberID: in.MemberID, GroupValue: g, InvitedBy: sqlval.OptionalString(actor.MemberID),
	}); err != nil {
		return nil, err
	}
	if x.Status == CampaignOpen && !existed {
		notice := x.notification("campaign_invite")
		if g != nil {
			if l, err := labelsOf(ctx, tx, []string{*g}); err == nil {
				notice.Group = new(l[*g])
			}
		}
		if err := notice.send(ctx, tx, []string{in.MemberID}); err != nil {
			return nil, err
		}
	}
	payload := campaignInvite{MemberID: in.MemberID, Group: g}
	if err := audited(ctx, tx, actor, "demand.campaign.invite", id, payload); err != nil {
		return nil, err
	}
	all, err := c.invites(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, v := range all {
		if v.MemberID == in.MemberID {
			return &v, nil
		}
	}
	return nil, engine.ErrNotFound
}

// Uninvite toglie un invito.
func (c *Campaigns) Uninvite(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, memberID string) error {
	if err := c.requireManage(actor); err != nil {
		return err
	}
	if _, err := c.Get(ctx, tx, actor, id); err != nil {
		return err
	}
	if !uuidShaped(memberID) {
		return engine.ErrNotFound
	}
	removed, err := planningsql.New(tx).DeleteInvite(ctx, planningsql.DeleteInviteParams{CampaignID: id, MemberID: memberID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return engine.ErrNotFound
	}
	return audited(ctx, tx, actor, "demand.campaign.invite", id, campaignRemoval{Removed: memberID})
}

// GroupChoice è un valore possibile del campo di raggruppamento.
type GroupChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// GroupChoices elenca i valori tra cui scegliere il gruppo di un invito o di una scadenza: le opzioni del campo, se
// è a scelta; altrimenti i valori già usati dalle richieste della campagna. Con field = "subgroup" quelli del
// sottogruppo.
func (c *Campaigns) GroupChoices(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, which string) ([]GroupChoice, error) {
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	f := x.GroupField
	if which == "subgroup" {
		f = x.SubgroupField
	}
	out := []GroupChoice{}
	if f == nil {
		return out, nil
	}
	choices, err := planningsql.New(tx).ListGroupChoices(ctx, *f)
	if err != nil {
		return nil, err
	}
	for _, choice := range choices {
		out = append(out, GroupChoice(choice))
	}
	if len(out) > 0 {
		return out, nil
	}
	reqs, err := c.requestsOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var vals []string
	for _, r := range reqs {
		v := r.Group
		if which == "subgroup" {
			v = r.Subgroup
		}
		if v != nil && !seen[*v] {
			seen[*v] = true
			vals = append(vals, *v)
		}
	}
	lab, err := labelsOf(ctx, tx, vals)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		out = append(out, GroupChoice{Value: v, Label: lab[v]})
	}
	return out, nil
}

// StripDeadline è la scadenza che il portale mostra alla persona.
type StripDeadline struct {
	PhaseLabel string  `json:"phase_label"`
	DueOn      string  `json:"due_on"`
	Group      *string `json:"group_value"`
	Note       string  `json:"note"`
}

// Strip è la fascia della campagna nel portale: la fase corrente e la scadenza del gruppo della persona, se c'è,
// altrimenti quella generale. Non porta nient'altro della campagna: il richiedente non vede il portafoglio.
type Strip struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	FiscalYear string         `json:"fiscal_year"`
	Phase      *Phase         `json:"phase"`
	Deadline   *StripDeadline `json:"deadline"`
	GroupField *string        `json:"group_field"`
	GroupValue *string        `json:"group_value"`
	GroupLabel string         `json:"group_label"`
	// Submissions: il periodo in cui si inviano le richieste, se la campagna lo limita.
	Submissions *StripPeriod `json:"submissions"`
}

// StripPeriod è il periodo della raccolta come lo legge chi scrive una richiesta: Closed dice che oggi non si invia.
type StripPeriod struct {
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
	Closed   bool    `json:"closed"`
}

// submissionPeriod è il periodo da mostrare per una campagna che limita gli invii.
func submissionPeriod(phases []Phase, today string) *StripPeriod {
	for _, p := range phases {
		if p.Key == PhaseCollect {
			return &StripPeriod{StartsOn: p.StartsOn, EndsOn: p.EndsOn,
				Closed: (p.StartsOn != nil && *p.StartsOn > today) || (p.EndsOn != nil && *p.EndsOn < today)}
		}
	}
	return nil
}

// Current è la fascia della campagna aperta per la persona (null se non ce n'è). La vede chiunque sia nel portale.
func (c *Campaigns) Current(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Strip, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	q := planningsql.New(tx)
	campaign, err := q.CurrentCampaign(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := Strip{ID: campaign.ID, Title: campaign.Title, FiscalYear: campaign.FiscalYear, GroupField: campaign.GroupField}
	phases, err := campaignPhases(ctx, tx, s.ID)
	if err != nil {
		return nil, err
	}
	today := day(time.Now().UTC())
	s.Phase = currentPhase(phases, today)
	if campaign.HoldSubmissions {
		s.Submissions = submissionPeriod(phases, today)
	}
	if s.Phase != nil {
		s.Phase.Current = true
	}
	s.GroupValue, err = q.InviteGroup(ctx, planningsql.InviteGroupParams{CampaignID: s.ID, MemberID: actor.MemberID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if s.GroupValue != nil {
		if l, err := labelsOf(ctx, tx, []string{*s.GroupValue}); err == nil {
			s.GroupLabel = l[*s.GroupValue]
		}
	}
	// La prossima scadenza: prima quella del gruppo della persona, poi quella generale.
	d, err := q.NextDeadline(ctx, planningsql.NextDeadlineParams{CampaignID: s.ID, Today: today, GroupValue: s.GroupValue})
	if err == nil {
		s.Deadline = &StripDeadline{PhaseLabel: d.PhaseLabel, DueOn: d.DueOn, Group: d.GroupValue, Note: d.Note}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return &s, nil
}

// Year è un esercizio per cui si può aprire una campagna.
type Year struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date"`
	EnvelopeCents *int64  `json:"envelope_cents"`
	CampaignID    *string `json:"campaign_id"`
}

// FieldChoice è un campo della richiesta con cui si può raggruppare.
type FieldChoice struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	DataType string `json:"data_type"`
}

// Years elenca gli esercizi con il plafond e la campagna che hanno già.
func (c *Campaigns) Years(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Year, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := planningsql.New(tx).ListYears(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Year, len(rows))
	for i, row := range rows {
		out[i] = Year(row)
	}
	return out, nil
}

// Fields elenca i campi a valore singolo della richiesta con cui si può raggruppare la campagna.
func (c *Campaigns) Fields(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]FieldChoice, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := planningsql.New(tx).ListGroupFields(ctx, TypeKey)
	if err != nil {
		return nil, err
	}
	out := make([]FieldChoice, len(rows))
	for i, row := range rows {
		out[i] = FieldChoice(row)
	}
	return out, nil
}
