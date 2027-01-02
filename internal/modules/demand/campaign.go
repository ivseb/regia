package demand

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/modules/governance"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// La campagna di demand è il contenitore del ciclo annuale del demand per un esercizio: le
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
	{"collect", "Raccolta idee"},
	{"refine", "Messa a punto"},
	{"estimate", "Stime e pianificazione"},
	{"consolidate", "Consolidamento del portafoglio"},
}

// Fasi che il codice conosce: nella raccolta una richiesta ancora in Bozza è incompleta; nelle stime lo è una
// richiesta senza stima. Il consolidamento è la fase dalla quale si può chiudere.
const (
	PhaseCollect     = "collect"
	PhaseEstimate    = "estimate"
	PhaseConsolidate = "consolidate"
)

// Il demand management che riceve i solleciti oltre agli invitati.
const demandGroupName = "Demand management"

// Campaigns è il servizio delle campagne.
type Campaigns struct {
	// SetDraft, se impostata, porta la bozza del budget di una richiesta all'importo deciso con la gara. La collega chi conosce
	// anche la finanza.
	SetDraft func(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, fiscalYearID string, cents, laterCents int64) error
	// ApproveBudget, se impostata, approva il budget di una richiesta dentro una campagna approvata tutta insieme.
	ApproveBudget func(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CampaignGrant) error
	eng           *engine.Service
	rank          *portfolio.Service
	gov           *governance.Service
	approvals     *approval.Service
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
	EnvelopeCents  *int64     `json:"envelope_cents"` // quanto si può vincere: il fondo della gara o il budget dell'anno
	Fund           string     `json:"fund"`
	Phases         []Phase    `json:"phases"`
	CurrentPhase   *Phase     `json:"current_phase"`
	Requests       int        `json:"requests"`
	CommittedCents int64      `json:"committed_cents"`
	Invites        int        `json:"invites"`
	CanManage      bool       `json:"can_manage"`
	CreatedAt      time.Time  `json:"created_at"`
	// ClosesFrom: il giorno da cui si può chiudere, se non è ancora arrivato. CanCloseEarly: chi guarda può farlo prima.
	ClosesFrom    *string `json:"closes_from"`
	CanCloseEarly bool    `json:"can_close_early"`
	// BudgetsSent: quanti budget decisi qui sono andati in approvazione dopo la chiusura; se ce n'è, non si riapre più.
	BudgetsSent int32 `json:"budgets_sent"`
	// Approval: la decisione sola per tutte le richieste dentro, se è stata chiesta.
	Approval *CampaignApproval `json:"approval"`
	Rules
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
	RulesInput
}

var keyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (c *Campaigns) canManage(a engine.Actor) bool { return a.Has(rbac.DemandCampaigns) }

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

// checkField: la chiave deve essere quella di un campo definito (o vuota).
func checkField(ctx context.Context, tx pgx.Tx, field, v string) error {
	if v == "" {
		return nil
	}
	ok, err := campaignsql.New(tx).IsSingleValueField(ctx, v)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidParam("validation.campagna.field_unknown", field, "field", v, "il campo «%s» non esiste o ha più valori", v)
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
	q := campaignsql.New(tx)
	if err := q.DeleteOtherPhases(ctx, campaignsql.DeleteOtherPhasesParams{CampaignID: id, Keys: phaseKeys(in)}); err != nil {
		return err
	}
	for i, p := range in {
		if err := q.UpsertPhase(ctx, campaignsql.UpsertPhaseParams{
			CampaignID: id, Key: p.Key, Ordinal: int32(i + 1), Label: p.Label, StartsOn: p.StartsOn, EndsOn: p.EndsOn,
		}); err != nil {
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
	q := campaignsql.New(tx)
	fy, err := q.FiscalYearName(ctx, in.FiscalYearID)
	if err != nil {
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
	taken, err := q.HasCampaign(ctx, in.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, engine.InvalidParam("validation.campagna.year_taken", "fiscal_year_id", "year", fy, "per l'esercizio %s c'è già una campagna", fy)
	}
	phases := in.Phases
	if len(phases) == 0 {
		phases = defaultPhaseInputs(time.Now().UTC().Truncate(24 * time.Hour))
	}
	phases, err = normPhases(phases)
	if err != nil {
		return nil, err
	}
	id, err := q.CreateCampaign(ctx, campaignsql.CreateCampaignParams{
		FiscalYearID: in.FiscalYearID, Title: in.Title, GroupField: in.GroupField, SubgroupField: in.SubgroupField,
		Note: strings.TrimSpace(in.Note), CreatedBy: sqlval.OptionalString(actor.MemberID),
	})
	if err != nil {
		return nil, err
	}
	if err := c.writePhases(ctx, tx, id, phases); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.create", id, campaignCreated{Title: in.Title, FiscalYear: fy}); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}

// Update cambia titolo, campi di raggruppamento, nota, fasi e regole (non di una campagna chiusa).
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
	q := campaignsql.New(tx)
	var changed campaignChanges
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 200 {
			return nil, engine.InvalidCode("validation.too_long", "title", "il titolo è troppo lungo")
		}
		if err := q.SetTitle(ctx, campaignsql.SetTitleParams{ID: id, Title: t}); err != nil {
			return nil, err
		}
		changed.Title = &t
	}
	changed.GroupField, err = setCampaignGroupField(ctx, tx, id, "group_field", in.GroupField)
	if err != nil {
		return nil, err
	}
	changed.SubgroupField, err = setCampaignGroupField(ctx, tx, id, "subgroup_field", in.SubgroupField)
	if err != nil {
		return nil, err
	}
	if in.Note != nil {
		if len(*in.Note) > 2000 {
			return nil, engine.InvalidCode("validation.too_long", "note", "la nota è troppo lunga")
		}
		if err := q.SetNote(ctx, campaignsql.SetNoteParams{ID: id, Note: strings.TrimSpace(*in.Note)}); err != nil {
			return nil, err
		}
		changed.Note = true
	}
	if in.Phases != nil {
		ph, err := normPhases(*in.Phases)
		if err != nil {
			return nil, err
		}
		if err := c.writePhases(ctx, tx, id, ph); err != nil {
			return nil, err
		}
		if err := q.TouchCampaign(ctx, id); err != nil {
			return nil, err
		}
		changed.Phases = new(len(ph))
	}
	phases, err := campaignPhases(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if changed.Rules, err = saveRules(ctx, tx, cur, in.RulesInput, phases); err != nil {
		return nil, err
	}
	if changed != (campaignChanges{}) {
		if err := audited(ctx, tx, actor, "demand.campaign.update", id, changed); err != nil {
			return nil, err
		}
	}
	return c.Get(ctx, tx, actor, id)
}

func setCampaignGroupField(ctx context.Context, tx pgx.Tx, id, field string, input *string) (*string, error) {
	if input == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*input)
	if err := checkField(ctx, tx, field, value); err != nil {
		return nil, err
	}
	q := campaignsql.New(tx)
	if field == "group_field" {
		return &value, q.SetGroupField(ctx, campaignsql.SetGroupFieldParams{ID: id, GroupField: value})
	}
	return &value, q.SetSubgroupField(ctx, campaignsql.SetSubgroupFieldParams{ID: id, SubgroupField: value})
}

func campaignFromRow(r campaignsql.GetCampaignRow) *Campaign {
	return &Campaign{
		ID: r.ID, FiscalYearID: r.FiscalYearID, FiscalYear: r.FiscalYear, Title: r.Title, Status: r.Status,
		GroupField: r.GroupField, SubgroupField: r.SubgroupField, OpenedAt: r.OpenedAt, ClosedAt: r.ClosedAt,
		BaselineID: r.BaselineID, Note: r.Note, EnvelopeCents: r.EnvelopeCents, CreatedAt: r.CreatedAt,
		Requests: int(r.Requests), Invites: int(r.Invites),
		Rules: Rules{HoldSubmissions: r.HoldSubmissions, HoldBudgets: r.HoldBudgets, FundID: sqlval.Deref(r.FundID)}, Fund: r.Fund,
	}
}

func openCampaigns(ctx context.Context, tx pgx.Tx) ([]*Campaign, error) {
	rows, err := campaignsql.New(tx).ListOpenCampaigns(ctx)
	if err != nil {
		return nil, err
	}
	open := make([]*Campaign, len(rows))
	for i, r := range rows {
		open[i] = campaignFromRow(campaignsql.GetCampaignRow(r))
	}
	return open, nil
}

func optionalDay(d *time.Time) *string {
	if d == nil {
		return nil
	}
	return new(day(*d))
}

func campaignPhases(ctx context.Context, tx pgx.Tx, id string) ([]Phase, error) {
	rows, err := campaignsql.New(tx).ListPhases(ctx, id)
	if err != nil {
		return nil, err
	}
	phases := make([]Phase, len(rows))
	for i, r := range rows {
		phases[i] = Phase{
			Key: r.Key, Ordinal: int(r.Ordinal), Label: r.Label,
			StartsOn: optionalDay(r.StartsOn), EndsOn: optionalDay(r.EndsOn),
		}
	}
	return phases, nil
}

func (c *Campaigns) decorate(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign) error {
	x.CanManage = c.canManage(actor)
	phases, err := campaignPhases(ctx, tx, x.ID)
	if err != nil {
		return err
	}
	x.Phases = phases
	x.CurrentPhase = currentPhase(x.Phases, day(time.Now().UTC()))
	if x.CurrentPhase != nil {
		for i := range x.Phases {
			x.Phases[i].Current = x.Phases[i].Key == x.CurrentPhase.Key
		}
	}
	reqs, err := requestsOf(ctx, tx, x)
	if err != nil {
		return err
	}
	for _, a := range reqs {
		if a.PaidBy == "" { // le altre le paga la loro area: non pesano sui soldi in gara
			x.CommittedCents += a.AmountCents
		}
	}
	return x.closing(ctx, tx, actor, c.approvals)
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
	row, err := campaignsql.New(tx).GetCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	x := campaignFromRow(row)
	return x, c.decorate(ctx, tx, actor, x)
}

// List elenca le campagne, dalla più recente.
func (c *Campaigns) List(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]*Campaign, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := campaignsql.New(tx).ListCampaigns(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*Campaign, len(rows))
	for i, r := range rows {
		x := campaignFromRow(campaignsql.GetCampaignRow(r))
		out[i] = x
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
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è chiusa")
	}
	q := campaignsql.New(tx)
	if err := q.OpenCampaign(ctx, campaignsql.OpenCampaignParams{ID: id, OpenedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	// Chi è già stato invitato in bozza riceve ora l'avviso di apertura.
	who, err := q.ListInvitedMembers(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := cur.notification("campaign_open").send(ctx, tx, who); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.open", id, campaignOpened{Invited: len(who)}); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}
