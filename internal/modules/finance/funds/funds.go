// Package funds gestisce i soldi dell'anno che non sono di nessuna area: i fondi per i progetti, i periodi in cui si sbloccano,
// ciò che è promesso per gli anni dopo e le rate di ogni progetto. È tutto facoltativo: chi non crea fondi né periodi lavora
// con i soli budget delle aree.
package funds

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/funds/internal/fundsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"finance.fund.kept_promised": {It: "Non si può togliere: {amount} sono promessi a dei progetti.", En: "It cannot be removed: {amount} is promised to projects."},
		"finance.fund.kept_campaign": {It: "Non si può togliere finché la campagna «{campaign}» è in corso.", En: "It cannot be removed while the campaign “{campaign}” is running."},
		"finance.fund.kept_money":    {It: "Non si può togliere: ha {amount}. Porta prima il suo budget a zero.", En: "It cannot be removed: it holds {amount}. Bring its budget to zero first."},
		"finance.fund.kept_used":     {It: "Non si può togliere: dei lavori usano i suoi soldi.", En: "It cannot be removed: some work uses its money."},
	})
}

const (
	maxName = 120
	maxNote = 500
)

// Service lavora sui fondi appoggiandosi alla finanza, che possiede budget e stanziamenti.
type Service struct{ fin *finance.Service }

// New collega i fondi alla finanza.
func New(fin *finance.Service) *Service { return &Service{fin: fin} }

// Fund è un fondo con i suoi numeri in un periodo.
type Fund struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Owner  *Named `json:"owner"`
	Body   *Named `json:"body"`
	Over   *int64 `json:"propose_over_cents"`
	NodeID string `json:"node_id"`
	// AmountCents: messi nel fondo; GivenCents: già dati con budget approvati; PromisedCents: promessi ai lavori degli anni prima.
	AmountCents   int64     `json:"amount_cents"`
	GivenCents    int64     `json:"given_cents"`
	PromisedCents int64     `json:"promised_cents"`
	Previous      *Leftover `json:"previous"`
	// Kept: perché adesso il fondo non si può togliere, per chi lo può fare; vuoto = si può.
	Kept string `json:"kept"`
}

// Named è una persona o un organo da mostrare per nome.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Leftover è quanto resta al fondo nel periodo prima, ancora aperto: passa al nuovo o torna alla finanza.
type Leftover struct {
	NodeID    string `json:"node_id"`
	Period    string `json:"period"`
	LeftCents int64  `json:"left_cents"`
	Carry     bool   `json:"carry"`
}

// Overview è tutto ciò che serve accanto alle aree di un periodo.
type Overview struct {
	Funds    []Fund      `json:"funds"`
	Release  ReleasePlan `json:"release"`
	Promises []Promise   `json:"promises"`
	Bodies   []Named     `json:"bodies"`
	// Unused: nessuno ha ancora usato i soldi dell'anno, quindi la finanza può rifare la divisione senza chiedere.
	Unused bool `json:"unused"`
	// CanManage: chi guarda crea fondi, cambia i periodi e decide sulle promesse.
	CanManage bool `json:"can_manage"`
}

// Overview legge fondi, periodi di sblocco e promesse di un periodo. I numeri dei fondi che chi guarda non segue non ci sono:
// li toglie la visibilità degli stanziamenti.
func (s *Service) Overview(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*Overview, error) {
	if !engine.IsUUID(periodID) {
		return nil, engine.ErrNotFound
	}
	q := fundsql.New(tx)
	out := &Overview{Funds: []Fund{}, Promises: []Promise{}, Bodies: []Named{}, CanManage: a.Has(rbac.FinanceWrite)}
	rows, err := q.Funds(ctx, periodID)
	if err != nil {
		return nil, err
	}
	reads := finance.CanRead(a)
	for _, r := range rows {
		if reads || (r.OwnerID != nil && *r.OwnerID == a.MemberID) {
			out.Funds = append(out.Funds, fundFromRow(r))
		}
	}
	year, err := q.YearOfPeriod(ctx, periodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if out.Release, err = releasePlan(ctx, q, fundsql.YearRow(year)); err != nil || !reads {
		return out, err
	}
	if out.Unused, err = s.fin.PeriodUnused(ctx, tx, periodID); err != nil {
		return nil, err
	}
	if out.Promises, err = promises(ctx, q, periodID); err != nil || !out.CanManage {
		return out, err
	}
	if err := keptWhy(ctx, q, out.Funds); err != nil {
		return nil, err
	}
	bodies, err := q.Bodies(ctx)
	for _, b := range bodies {
		out.Bodies = append(out.Bodies, Named(b))
	}
	return out, err
}

// keptWhy scrive accanto a ogni fondo in uso perché non si può togliere.
func keptWhy(ctx context.Context, q *fundsql.Queries, funds []Fund) error {
	rows, err := q.FundsHeld(ctx)
	if err != nil {
		return err
	}
	lang := i18n.Lang(ctx)
	why := make(map[string]string, len(rows))
	for _, r := range rows {
		switch {
		case r.PromisedCents > 0:
			why[r.ID] = i18n.T(lang, "finance.fund.kept_promised", i18n.P{"amount": notify.Amount(lang, r.PromisedCents)})
		case r.Campaign != "":
			why[r.ID] = i18n.T(lang, "finance.fund.kept_campaign", i18n.P{"campaign": r.Campaign})
		case r.MoneyCents != 0:
			why[r.ID] = i18n.T(lang, "finance.fund.kept_money", i18n.P{"amount": notify.Amount(lang, r.MoneyCents)})
		case r.Used:
			why[r.ID] = i18n.T(lang, "finance.fund.kept_used")
		}
	}
	for i := range funds {
		funds[i].Kept = why[funds[i].ID]
	}
	return nil
}

func fundFromRow(r fundsql.FundsRow) Fund {
	f := Fund{ID: r.ID, Name: r.Name, Owner: named(r.OwnerID, r.Owner), Body: named(r.BodyID, r.Body), Over: r.ProposeOverCents,
		NodeID: sqlval.Deref(r.NodeID), AmountCents: r.AmountCents, GivenCents: r.GivenCents, PromisedCents: r.PromisedCents}
	if r.PreviousNode != "" && r.PreviousLeftCents > 0 {
		f.Previous = &Leftover{NodeID: r.PreviousNode, Period: r.PreviousPeriod, LeftCents: r.PreviousLeftCents, Carry: r.PreviousPolicy == "carry"}
	}
	return f
}

func named(id *string, name string) *Named {
	if id == nil {
		return nil
	}
	return &Named{ID: *id, Name: name}
}

// Input descrive un fondo. Senza Over il fondo si propone sempre; senza BodyID valgono le regole di approvazione dei budget.
type Input struct {
	Name    string `json:"name"`
	OwnerID string `json:"owner_id"`
	BodyID  string `json:"body_id"`
	Over    *int64 `json:"propose_over_cents"`
}

func (in *Input) check(ctx context.Context, q *fundsql.Queries) error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return engine.Required("name", "scrivi il nome del fondo")
	case utf8.RuneCountInString(in.Name) > maxName:
		return engine.InvalidCode("validation.too_long", "name", "il nome è troppo lungo")
	case in.Over != nil && *in.Over < 0:
		return engine.InvalidCode("validation.not_negative", "propose_over_cents", "l'importo non può essere negativo")
	}
	if in.OwnerID != "" {
		if ok, err := q.MemberExists(ctx, in.OwnerID); err != nil {
			return err
		} else if !ok {
			return engine.NotFound("owner_id", "", "persona inesistente")
		}
	}
	if in.BodyID != "" {
		if ok, err := q.BodyExists(ctx, in.BodyID); err != nil {
			return err
		} else if !ok {
			return engine.NotFound("body_id", "", "organo inesistente")
		}
	}
	return nil
}

// fundAudit è ciò che resta nel registro quando un fondo cambia.
type fundAudit struct {
	Name    string `json:"name"`
	OwnerID string `json:"owner_id,omitempty"`
	BodyID  string `json:"body_id,omitempty"`
	Over    *int64 `json:"propose_over_cents,omitempty"`
}

// Create crea un fondo; i soldi ci si mettono dividendo l'anno.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, a engine.Actor, in Input) (string, error) {
	q := fundsql.New(tx)
	if err := may(a, in.check(ctx, q)); err != nil {
		return "", err
	}
	id, err := q.AddFund(ctx, fundsql.AddFundParams{Name: in.Name, OwnerID: sqlval.OptionalString(in.OwnerID), BodyID: sqlval.OptionalString(in.BodyID),
		ProposeOverCents: in.Over, CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return "", sameName(err)
	}
	return id, logged(ctx, tx, a, "budget.fund.create", "budget_fund", id, fundAudit(in))
}

// Update cambia nome, persone e soglia di un fondo.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in Input) error {
	q := fundsql.New(tx)
	if err := may(a, in.check(ctx, q)); err != nil {
		return err
	}
	f, err := fundByID(ctx, q, id)
	if err != nil {
		return err
	}
	if err := q.SaveFund(ctx, fundsql.SaveFundParams{ID: f.ID, Name: in.Name, OwnerID: sqlval.OptionalString(in.OwnerID),
		BodyID: sqlval.OptionalString(in.BodyID), ProposeOverCents: in.Over}); err != nil {
		return sameName(err)
	}
	if err := q.RenameFundNodes(ctx, fundsql.RenameFundNodesParams{FundID: f.ID, Name: in.Name}); err != nil {
		return err
	}
	return logged(ctx, tx, a, "budget.fund.update", "budget_fund", f.ID, fundAudit(in))
}

// Archive toglie un fondo che non ha soldi negli esercizi aperti, né promesse, né una gara in corso. Gli anni chiusi restano com'erano.
func (s *Service) Archive(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if err := may(a, nil); err != nil {
		return err
	}
	q := fundsql.New(tx)
	f, err := fundByID(ctx, q, id)
	if err != nil {
		return err
	}
	if used, err := q.FundInUse(ctx, f.ID); err != nil {
		return err
	} else if used {
		return engine.InvalidCode("validation.finance.fund_in_use", "id", "il fondo ha soldi promessi a dei progetti o una campagna in corso: si toglie quando non servono più")
	}
	nodes, err := q.OpenFundNodes(ctx, &f.ID)
	if err != nil {
		return err
	}
	archived := true
	for _, n := range nodes {
		if _, err := s.fin.PatchNode(ctx, tx, a, n, finance.NodePatch{Archived: &archived}); err != nil {
			return err
		}
	}
	if err := q.ArchiveFund(ctx, f.ID); err != nil {
		return err
	}
	return logged(ctx, tx, a, "budget.fund.archive", "budget_fund", f.ID, fundAudit{Name: f.Name})
}

func fundByID(ctx context.Context, q *fundsql.Queries, id string) (fundsql.FundRow, error) {
	f, err := q.Fund(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && f.Archived) {
		return f, engine.ErrNotFound
	}
	return f, err
}

// may: fondi, periodi e promesse li gestisce chi gestisce il budget. L'errore già trovato si dice solo a chi può.
func may(a engine.Actor, err error) error {
	if !a.Has(rbac.FinanceWrite) {
		return engine.ErrForbidden
	}
	return err
}

func sameName(err error) error {
	if strings.Contains(err.Error(), "23505") {
		return engine.Duplicate("name", "c'è già un fondo con questo nome")
	}
	return err
}

func logged(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}
