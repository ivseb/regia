package demand

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
)

// La campagna di demand (ondata 5, C11) è il contenitore del ciclo annuale del demand per un esercizio: le
// fasi con le date, le scadenze per programma o stream, gli inviti al portale, il censimento delle richieste
// fino alla capienza del plafond e, alla chiusura, la baseline del portafoglio. Si appoggia su richieste,
// scorecard, graduatoria e plafond che esistono già: non li duplica.

// Stati della campagna.
const (
	CampaignDraft  = "draft"
	CampaignOpen   = "open"
	CampaignClosed = "closed"
)

// Le fasi di partenza: si rinominano e si spostano.
var defaultPhases = []struct{ Key, Label string }{
	{"raccolta", "Raccolta idee"},
	{"messa_a_punto", "Messa a punto"},
	{"stime", "Stime e pianificazione"},
	{"consolidamento", "Consolidamento del portafoglio"},
}

// Fasi che il codice conosce: nella raccolta una richiesta ancora in Bozza è incompleta; nelle stime lo è una
// richiesta senza stima. Il consolidamento è la fase dalla quale si può chiudere.
const (
	PhaseCollect     = "raccolta"
	PhaseEstimate    = "stime"
	PhaseConsolidate = "consolidamento"
)

// Il demand management che riceve i solleciti oltre agli invitati.
const demandGroupName = "Demand management"

// Campaigns è il servizio delle campagne.
type Campaigns struct {
	eng  *engine.Service
	rank *portfolio.Service
	gov  *governance.Service
}

// NewCampaigns collega le campagne al motore, alla graduatoria e alla governance (workshop).
func NewCampaigns(eng *engine.Service, rank *portfolio.Service, gov *governance.Service) *Campaigns {
	return &Campaigns{eng: eng, rank: rank, gov: gov}
}

// Phase è una fase con le sue date.
type Phase struct {
	Key      string  `json:"key"`
	Ordinal  int     `json:"ordinal"`
	Label    string  `json:"label"`
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
	// Current: oggi cade nelle date della fase (calcolata, non salvata).
	Current bool `json:"current"`
}

// PhaseInput è una fase in ingresso (creazione e modifica).
type PhaseInput struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
}

// Campaign è la campagna con le sue fasi.
type Campaign struct {
	ID             string     `json:"id"`
	FiscalYearID   string     `json:"fiscal_year_id"`
	FiscalYear     string     `json:"fiscal_year"`
	Title          string     `json:"title"`
	Status         string     `json:"status"`
	GroupField     *string    `json:"group_field"`
	SubgroupField  *string    `json:"subgroup_field"`
	OpenedAt       *time.Time `json:"opened_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	BaselineID     *string    `json:"baseline_id"`
	Note           string     `json:"note"`
	EnvelopeCents  *int64     `json:"envelope_cents"`
	Phases         []Phase    `json:"phases"`
	CurrentPhase   *Phase     `json:"current_phase"`
	Requests       int        `json:"requests"`
	CommittedCents int64      `json:"committed_cents"`
	Invites        int        `json:"invites"`
	CanManage      bool       `json:"can_manage"`
	CreatedAt      time.Time  `json:"created_at"`
}

// CreateInput: nuova campagna di un esercizio.
type CreateInput struct {
	FiscalYearID  string       `json:"fiscal_year_id"`
	Title         string       `json:"title"`
	GroupField    string       `json:"group_field"`
	SubgroupField string       `json:"subgroup_field"`
	Note          string       `json:"note"`
	Phases        []PhaseInput `json:"phases"`
}

// UpdateInput: modifica; i campi assenti restano come sono.
type UpdateInput struct {
	Title         *string       `json:"title"`
	GroupField    *string       `json:"group_field"`
	SubgroupField *string       `json:"subgroup_field"`
	Note          *string       `json:"note"`
	Phases        *[]PhaseInput `json:"phases"`
}

var keyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (c *Campaigns) canManage(a engine.Actor) bool { return a.Has(rbac.PortfolioAdmin) }

func (c *Campaigns) requireRead(a engine.Actor) error {
	if !a.Has(rbac.ElementRead) {
		return engine.ErrForbidden
	}
	return nil
}

func (c *Campaigns) requireManage(a engine.Actor) error {
	if !c.canManage(a) {
		return engine.ErrForbidden
	}
	return nil
}

func day(t time.Time) string { return t.Format("2006-01-02") }

func parseDay(field, v string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(v))
	if err != nil {
		return t, engine.InvalidCode("validation.date_invalid", field, "la data non è valida (AAAA-MM-GG)")
	}
	return t, nil
}

func audited(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "demand_campaign", EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: payload})
}

// checkField: la chiave deve essere quella di un campo definito (o vuota).
func checkField(ctx context.Context, tx pgx.Tx, field, v string) error {
	if v == "" {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from field_defs where key = $1 and not is_multi)`, v).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return engine.InvalidParams("validation.campagna.field_unknown", field, map[string]any{"field": v}, "il campo «%s» non esiste o ha più valori", v)
	}
	return nil
}

func normPhases(in []PhaseInput) ([]PhaseInput, error) {
	if len(in) == 0 {
		return nil, engine.InvalidCode("validation.campagna.phases_required", "phases", "serve almeno una fase")
	}
	seen := map[string]bool{}
	for i := range in {
		in[i].Key = strings.TrimSpace(in[i].Key)
		in[i].Label = strings.TrimSpace(in[i].Label)
		if !keyRE.MatchString(in[i].Key) || in[i].Label == "" {
			return nil, engine.InvalidCode("validation.campagna.phase_invalid", "phases", "ogni fase ha una chiave (lettere minuscole, cifre, trattino basso) e un nome")
		}
		if seen[in[i].Key] {
			return nil, engine.InvalidCode("validation.duplicate", "phases", "due fasi hanno la stessa chiave")
		}
		seen[in[i].Key] = true
		var s, e time.Time
		var err error
		if in[i].StartsOn != nil && *in[i].StartsOn != "" {
			if s, err = parseDay("phases", *in[i].StartsOn); err != nil {
				return nil, err
			}
		} else {
			in[i].StartsOn = nil
		}
		if in[i].EndsOn != nil && *in[i].EndsOn != "" {
			if e, err = parseDay("phases", *in[i].EndsOn); err != nil {
				return nil, err
			}
		} else {
			in[i].EndsOn = nil
		}
		if in[i].StartsOn != nil && in[i].EndsOn != nil && e.Before(s) {
			return nil, engine.InvalidCode("validation.campagna.phase_dates", "phases", "la fine di una fase non può precedere il suo inizio")
		}
	}
	return in, nil
}

func (c *Campaigns) writePhases(ctx context.Context, tx pgx.Tx, id string, in []PhaseInput) error {
	if _, err := tx.Exec(ctx, `delete from demand_campaign_phases where campaign_id = $1 and not (key = any($2))`, id, phaseKeys(in)); err != nil {
		return err
	}
	for i, p := range in {
		if _, err := tx.Exec(ctx, `insert into demand_campaign_phases (tenant_id, campaign_id, key, ordinal, label, starts_on, ends_on)
			values (app_tenant(), $1, $2, $3, $4, $5::date, $6::date)
			on conflict (tenant_id, campaign_id, key) do update set ordinal = excluded.ordinal, label = excluded.label,
			  starts_on = excluded.starts_on, ends_on = excluded.ends_on`, id, p.Key, i+1, p.Label, p.StartsOn, p.EndsOn); err != nil {
			return err
		}
	}
	return nil
}

func phaseKeys(in []PhaseInput) []string {
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = p.Key
	}
	return out
}

// defaultPhaseInputs: le quattro fasi di partenza, di un mese ciascuna a partire da oggi.
func defaultPhaseInputs(today time.Time) []PhaseInput {
	out := make([]PhaseInput, 0, len(defaultPhases))
	start := today
	for _, p := range defaultPhases {
		end := start.AddDate(0, 0, 29)
		s, e := day(start), day(end)
		out = append(out, PhaseInput{Key: p.Key, Label: p.Label, StartsOn: &s, EndsOn: &e})
		start = end.AddDate(0, 0, 1)
	}
	return out
}

// Create crea una campagna in bozza per l'esercizio indicato (una sola per esercizio).
func (c *Campaigns) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CreateInput) (*Campaign, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(in.Title) > 200 {
		return nil, engine.InvalidCode("validation.too_long", "title", "il titolo è troppo lungo")
	}
	if !uuidShaped(in.FiscalYearID) {
		return nil, engine.InvalidCode("validation.required", "fiscal_year_id", "scegli l'esercizio")
	}
	var fy string
	if err := tx.QueryRow(ctx, `select name from fiscal_years where id = $1`, in.FiscalYearID).Scan(&fy); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.not_found", "fiscal_year_id", "l'esercizio non esiste")
		}
		return nil, err
	}
	for f, v := range map[string]string{"group_field": in.GroupField, "subgroup_field": in.SubgroupField} {
		if err := checkField(ctx, tx, f, v); err != nil {
			return nil, err
		}
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from demand_campaigns where fiscal_year_id = $1)`, in.FiscalYearID).Scan(&taken); err != nil {
		return nil, err
	}
	if taken {
		return nil, engine.InvalidParams("validation.campagna.year_taken", "fiscal_year_id", map[string]any{"year": fy}, "per l'esercizio %s c'è già una campagna", fy)
	}
	phases := in.Phases
	if len(phases) == 0 {
		phases = defaultPhaseInputs(time.Now().UTC().Truncate(24 * time.Hour))
	}
	phases, err := normPhases(phases)
	if err != nil {
		return nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into demand_campaigns (tenant_id, fiscal_year_id, title, group_field, subgroup_field, note, created_by)
		values (app_tenant(), $1, $2, nullif($3, ''), nullif($4, ''), $5, $6::uuid) returning id::text`,
		in.FiscalYearID, in.Title, in.GroupField, in.SubgroupField, strings.TrimSpace(in.Note), nullableID(actor.MemberID)).Scan(&id); err != nil {
		return nil, err
	}
	if err := c.writePhases(ctx, tx, id, phases); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.create", id, map[string]any{"title": in.Title, "fiscal_year": fy}); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}

// Update cambia titolo, campi di raggruppamento, nota e fasi (non di una campagna chiusa).
func (c *Campaigns) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in UpdateInput) (*Campaign, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	cur, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == CampaignClosed {
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si modifica più")
	}
	changed := map[string]any{}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 200 {
			return nil, engine.InvalidCode("validation.too_long", "title", "il titolo è troppo lungo")
		}
		if _, err := tx.Exec(ctx, `update demand_campaigns set title = $2, updated_at = now() where id = $1`, id, t); err != nil {
			return nil, err
		}
		changed["title"] = t
	}
	for _, f := range []struct {
		name string
		v    *string
	}{{"group_field", in.GroupField}, {"subgroup_field", in.SubgroupField}} {
		if f.v == nil {
			continue
		}
		v := strings.TrimSpace(*f.v)
		if err := checkField(ctx, tx, f.name, v); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update demand_campaigns set `+f.name+` = nullif($2, ''), updated_at = now() where id = $1`, id, v); err != nil {
			return nil, err
		}
		changed[f.name] = v
	}
	if in.Note != nil {
		if len(*in.Note) > 2000 {
			return nil, engine.InvalidCode("validation.too_long", "note", "la nota è troppo lunga")
		}
		if _, err := tx.Exec(ctx, `update demand_campaigns set note = $2, updated_at = now() where id = $1`, id, strings.TrimSpace(*in.Note)); err != nil {
			return nil, err
		}
		changed["note"] = true
	}
	if in.Phases != nil {
		ph, err := normPhases(*in.Phases)
		if err != nil {
			return nil, err
		}
		if err := c.writePhases(ctx, tx, id, ph); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update demand_campaigns set updated_at = now() where id = $1`, id); err != nil {
			return nil, err
		}
		changed["phases"] = len(ph)
	}
	if len(changed) > 0 {
		if err := audited(ctx, tx, actor, "demand.campaign.update", id, changed); err != nil {
			return nil, err
		}
	}
	return c.Get(ctx, tx, actor, id)
}

const campaignSelect = `
	select c.id::text, c.fiscal_year_id::text, f.name, c.title, c.status, c.group_field, c.subgroup_field, c.opened_at, c.closed_at,
	       c.baseline_id::text, c.note, f.envelope_cents, c.created_at,
	       (select count(*) from ext_demand d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
	         where d.campaign_id = c.id and d.merged_into_element_id is null),
	       (select count(*) from demand_campaign_invites i where i.campaign_id = c.id)
	from demand_campaigns c join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id`

func (c *Campaigns) scan(row pgx.Row) (*Campaign, error) {
	var x Campaign
	if err := row.Scan(&x.ID, &x.FiscalYearID, &x.FiscalYear, &x.Title, &x.Status, &x.GroupField, &x.SubgroupField, &x.OpenedAt, &x.ClosedAt,
		&x.BaselineID, &x.Note, &x.EnvelopeCents, &x.CreatedAt, &x.Requests, &x.Invites); err != nil {
		return nil, err
	}
	return &x, nil
}

func (c *Campaigns) decorate(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign) error {
	x.CanManage = c.canManage(actor)
	rows, err := tx.Query(ctx, `select key, ordinal, label, starts_on::text, ends_on::text from demand_campaign_phases where campaign_id = $1 order by ordinal`, x.ID)
	if err != nil {
		return err
	}
	x.Phases, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Phase, error) {
		var p Phase
		err := r.Scan(&p.Key, &p.Ordinal, &p.Label, &p.StartsOn, &p.EndsOn)
		return p, err
	})
	if err != nil {
		return err
	}
	if x.Phases == nil {
		x.Phases = []Phase{}
	}
	x.CurrentPhase = currentPhase(x.Phases, day(time.Now().UTC()))
	if x.CurrentPhase != nil {
		for i := range x.Phases {
			x.Phases[i].Current = x.Phases[i].Key == x.CurrentPhase.Key
		}
	}
	reqs, err := c.requestsOf(ctx, tx, x)
	if err != nil {
		return err
	}
	for _, a := range reqs {
		x.CommittedCents += a.AmountCents
	}
	return nil
}

// currentPhase è la fase in cui cade oggi; se nessuna lo contiene, la prossima che comincia (null a campagna finita).
func currentPhase(ph []Phase, today string) *Phase {
	for i := range ph {
		p := &ph[i]
		if (p.StartsOn != nil || p.EndsOn != nil) && (p.StartsOn == nil || *p.StartsOn <= today) && (p.EndsOn == nil || *p.EndsOn >= today) {
			return p
		}
	}
	for i := range ph {
		if ph[i].StartsOn != nil && *ph[i].StartsOn > today {
			return &ph[i]
		}
	}
	return nil
}

// Get legge una campagna.
func (c *Campaigns) Get(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Campaign, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	if !uuidShaped(id) {
		return nil, engine.ErrNotFound
	}
	x, err := c.scan(tx.QueryRow(ctx, campaignSelect+` where c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return x, c.decorate(ctx, tx, actor, x)
}

// List elenca le campagne, dalla più recente.
func (c *Campaigns) List(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]*Campaign, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, campaignSelect+` order by f.start_date desc, c.created_at desc`)
	if err != nil {
		return nil, err
	}
	out := []*Campaign{}
	for rows.Next() {
		x, err := c.scan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, x := range out {
		if err := c.decorate(ctx, tx, actor, x); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Open apre la campagna: da qui le richieste del portale ne fanno parte e gli invitati ricevono l'avviso.
func (c *Campaigns) Open(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Campaign, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	cur, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	switch cur.Status {
	case CampaignOpen:
		return nil, engine.InvalidCode("validation.campagna.already_open", "status", "la campagna è già aperta")
	case CampaignClosed:
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa: non si riapre, si scrive una nuova baseline")
	}
	if _, err := tx.Exec(ctx, `update demand_campaigns set status = 'open', opened_at = now(), opened_by = $2::uuid, updated_at = now() where id = $1`,
		id, nullableID(actor.MemberID)); err != nil {
		return nil, err
	}
	// Chi è già stato invitato in bozza riceve ora l'avviso di apertura.
	rows, err := tx.Query(ctx, `select member_id::text from demand_campaign_invites where campaign_id = $1`, id)
	if err != nil {
		return nil, err
	}
	who, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if err := c.notify(ctx, tx, who, "campaign_open", cur, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.open", id, map[string]any{"invited": len(who)}); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}

// notify scrive l'avviso a chi indicato, sul canale delle notifiche (KindProject, evento campaign_*).
func (c *Campaigns) notify(ctx context.Context, tx pgx.Tx, members []string, event string, x *Campaign, extra map[string]any) error {
	if len(members) == 0 {
		return nil
	}
	p := map[string]any{"event": event, "campaign_id": x.ID, "campaign": x.Title, "year": x.FiscalYear}
	if x.CurrentPhase != nil {
		p["phase"] = x.CurrentPhase.Label
		if x.CurrentPhase.EndsOn != nil {
			p["until"] = *x.CurrentPhase.EndsOn
		}
	}
	for k, v := range extra {
		p[k] = v
	}
	_, err := notify.EmitDirect(ctx, tx, notify.KindProject, members, p)
	return err
}
