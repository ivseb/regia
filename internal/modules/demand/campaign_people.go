package demand

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func uuidShaped(s string) bool { return uuidRE.MatchString(s) }

// nullableID: il membro vuoto (un'azione di sistema) diventa null.
func nullableID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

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
	rows, err := tx.Query(ctx, `select i.member_id::text, m.display_name, i.group_value,
		coalesce((select name from options where id::text = i.group_value), (select title from elements where id::text = i.group_value), i.group_value, ''),
		i.invited_at, i.reminded_at
		from demand_campaign_invites i join members m on m.tenant_id = i.tenant_id and m.id = i.member_id
		where i.campaign_id = $1 order by m.display_name`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Invite, error) {
		var v Invite
		err := r.Scan(&v.MemberID, &v.Name, &v.Group, &v.GroupLabel, &v.InvitedAt, &v.RemindedAt)
		return v, err
	})
	if out == nil {
		out = []Invite{}
	}
	return out, err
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
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from members where id = $1 and status = 'active')`, in.MemberID).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.InvalidCode("validation.member_not_found", "member_id", "la persona non esiste o non è attiva")
	}
	g, err := groupKey(ctx, tx, x.GroupField, blank(in.GroupValue))
	if err != nil {
		return nil, err
	}
	var existed bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from demand_campaign_invites where campaign_id = $1 and member_id = $2)`, id, in.MemberID).Scan(&existed); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into demand_campaign_invites (tenant_id, campaign_id, member_id, group_value, invited_by)
		values (app_tenant(), $1, $2, $3, $4::uuid)
		on conflict (tenant_id, campaign_id, member_id) do update set group_value = excluded.group_value`, id, in.MemberID, g, nullableID(actor.MemberID)); err != nil {
		return nil, err
	}
	if x.Status == CampaignOpen && !existed {
		extra := map[string]any{}
		if g != nil {
			if l, err := labelsOf(ctx, tx, []string{*g}); err == nil {
				extra["group"] = l[*g]
			}
		}
		if err := c.notify(ctx, tx, []string{in.MemberID}, "campaign_invite", x, extra); err != nil {
			return nil, err
		}
	}
	payload := map[string]any{"member_id": in.MemberID}
	if g != nil {
		payload["group"] = *g
	}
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
	tag, err := tx.Exec(ctx, `delete from demand_campaign_invites where campaign_id = $1 and member_id = $2`, id, memberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.ErrNotFound
	}
	return audited(ctx, tx, actor, "demand.campaign.invite", id, map[string]any{"removed": memberID})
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
	rows, err := tx.Query(ctx, `select o.id::text, o.name from field_defs f join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
		where f.key = $1 and not o.archived order by o.ordinal, o.name`, *f)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (GroupChoice, error) {
		var g GroupChoice
		err := r.Scan(&g.Value, &g.Label)
		return g, err
	})
	if err != nil {
		return nil, err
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
	out = []GroupChoice{}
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
}

// Current è la fascia della campagna aperta per la persona (null se non ce n'è). La vede chiunque sia nel portale.
func (c *Campaigns) Current(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Strip, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	var s Strip
	err := tx.QueryRow(ctx, `select c.id::text, c.title, f.name, c.group_field from demand_campaigns c
		join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
		where c.status = 'open' order by f.start_date desc limit 1`).Scan(&s.ID, &s.Title, &s.FiscalYear, &s.GroupField)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select key, ordinal, label, starts_on::text, ends_on::text from demand_campaign_phases where campaign_id = $1 order by ordinal`, s.ID)
	if err != nil {
		return nil, err
	}
	phases, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Phase, error) {
		var p Phase
		err := r.Scan(&p.Key, &p.Ordinal, &p.Label, &p.StartsOn, &p.EndsOn)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	today := day(time.Now().UTC())
	s.Phase = currentPhase(phases, today)
	if s.Phase != nil {
		s.Phase.Current = true
	}
	if err := tx.QueryRow(ctx, `select group_value from demand_campaign_invites where campaign_id = $1 and member_id = $2`, s.ID, actor.MemberID).Scan(&s.GroupValue); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if s.GroupValue != nil {
		if l, err := labelsOf(ctx, tx, []string{*s.GroupValue}); err == nil {
			s.GroupLabel = l[*s.GroupValue]
		}
	}
	// La prossima scadenza: prima quella del gruppo della persona, poi quella generale.
	var d StripDeadline
	err = tx.QueryRow(ctx, `select p.label, d.due_on::text, d.group_value, d.note from demand_campaign_deadlines d
		join demand_campaign_phases p on p.tenant_id = d.tenant_id and p.campaign_id = d.campaign_id and p.key = d.phase_key
		where d.campaign_id = $1 and d.due_on >= $2::date and d.subgroup_value is null
		  and (d.group_value is null or d.group_value = $3::text)
		order by (d.group_value is null), d.due_on limit 1`, s.ID, today, s.GroupValue).Scan(&d.PhaseLabel, &d.DueOn, &d.Group, &d.Note)
	if err == nil {
		s.Deadline = &d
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
	rows, err := tx.Query(ctx, `select f.id::text, f.name, f.start_date::text, f.end_date::text, f.envelope_cents, c.id::text
		from fiscal_years f left join demand_campaigns c on c.tenant_id = f.tenant_id and c.fiscal_year_id = f.id
		order by f.start_date desc`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Year, error) {
		var y Year
		err := r.Scan(&y.ID, &y.Name, &y.StartDate, &y.EndDate, &y.EnvelopeCents, &y.CampaignID)
		return y, err
	})
	if out == nil {
		out = []Year{}
	}
	return out, err
}

// Fields elenca i campi a valore singolo della richiesta con cui si può raggruppare la campagna.
func (c *Campaigns) Fields(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]FieldChoice, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select distinct f.key, f.name, f.data_type from type_fields tf
		join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
		join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
		where t.key = $1 and not f.is_multi and f.data_type in ('enum', 'string', 'element', 'member', 'group')
		order by f.name`, TypeKey)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (FieldChoice, error) {
		var f FieldChoice
		err := r.Scan(&f.Key, &f.Name, &f.DataType)
		return f, err
	})
	if out == nil {
		out = []FieldChoice{}
	}
	return out, err
}
