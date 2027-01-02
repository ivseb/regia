package finance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Ore registrate e costi calcolati
// ---------------------------------------------------------------------

// WorkLog è una registrazione di ore su un elemento. CostCents è il costo in valuta base e resta nil se non c'è una tariffa valida;
// RateKind dice se la tariffa è della persona o del ruolo.
type WorkLog struct {
	ID         string `json:"id"`
	ElementID  string `json:"element_id"`
	ElementKey string `json:"element_key"`
	// Restricted: le ore sono su una richiesta riservata che chi guarda non vede.
	Restricted    bool     `json:"restricted,omitempty"`
	MemberID      string   `json:"member_id"`
	Member        string   `json:"member"`
	WorkDate      string   `json:"work_date"`
	Hours         float64  `json:"hours"`
	RoleKey       *string  `json:"role_key"`
	Capitalizable bool     `json:"capitalizable"`
	Text          *string  `json:"text"`
	CostCents     *int64   `json:"cost_base_cents"` // nil = nessuna tariffa valida
	RateKind      *string  `json:"rate_kind"`       // member | role
	HourlyCents   *int64   `json:"hourly_cents"`
	RateCurrency  *string  `json:"rate_currency"`
	FxRate        *float64 `json:"fx_rate"`
}

// WorkLogFilter restringe le ore per elemento, persona e intervallo di date (From e To in AAAA-MM-GG); i campi vuoti non filtrano.
type WorkLogFilter struct {
	Element  string
	MemberID string
	From, To string
}

// WorkLogs elenca le ore secondo il filtro; serve il permesso di lettura sulla finanza.
func (s *Service) WorkLogs(ctx context.Context, tx pgx.Tx, actor engine.Actor, f WorkLogFilter) ([]WorkLog, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	var elementID string
	if f.Element != "" {
		el, err := s.eng.Get(ctx, tx, actor, f.Element)
		if err != nil {
			return nil, err
		}
		elementID = el.ID
	}
	var from, to *time.Time
	if f.From != "" {
		d, err := parseDate("from", f.From)
		if err != nil {
			return nil, err
		}
		from = &d
	}
	if f.To != "" {
		d, err := parseDate("to", f.To)
		if err != nil {
			return nil, err
		}
		to = &d
	}
	rows, err := allocsql.New(tx).ListWorkLogs(ctx, allocsql.ListWorkLogsParams{ElementID: sqlval.OptionalString(elementID), MemberID: f.MemberID,
		FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	out := make([]WorkLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkLog{ID: r.ID, ElementID: r.ElementID, ElementKey: r.ElementKey, Restricted: r.Restricted, MemberID: r.MemberID,
			Member: r.Member, WorkDate: r.WorkDate.Format(time.DateOnly), Hours: hoursOfMinutes(r.Minutes), RoleKey: r.RoleKey,
			Capitalizable: r.Capitalizable, Text: r.Text, CostCents: r.AmountBaseCents, RateKind: r.RateKind, HourlyCents: r.HourlyCents,
			RateCurrency: r.Currency, FxRate: r.FxRate})
	}
	return out, nil
}

// WorkLogInput: ore inserite a mano (il time tracking arriverà con il work management).
type WorkLogInput struct {
	Element       string  `json:"element"`
	MemberID      string  `json:"member_id"`
	WorkDate      string  `json:"work_date"`
	Hours         float64 `json:"hours"`
	RoleKey       *string `json:"role_key"`
	Capitalizable bool    `json:"capitalizable"`
	Text          *string `json:"text"`
}

// CreateWorkLog registra ore su un elemento per una persona (chi chiama se manca), da più di 0 a 24 ore; servono lettura e scrittura sulla finanza.
// Ne calcola subito il costo con la tariffa valida.
func (s *Service) CreateWorkLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, in WorkLogInput) (*WorkLog, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
	d, err := parseDate("work_date", in.WorkDate)
	if err != nil {
		return nil, err
	}
	minutes := int(math.Round(in.Hours * 60))
	if minutes <= 0 || minutes > 24*60 {
		return nil, engine.OutOfRange("hours", 0, 24, "ore tra 0 e 24")
	}
	if in.MemberID == "" {
		in.MemberID = actor.MemberID
	}
	q := allocsql.New(tx)
	ok, err := q.MemberExists(ctx, in.MemberID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.NotFound("member_id", "member", "persona inesistente")
	}
	id := db.NewID()
	if err := q.AddWorkLog(ctx, allocsql.AddWorkLogParams{ID: id, ElementID: el.ID, MemberID: in.MemberID, WorkDate: d, Minutes: int32(minutes),
		RoleKey: NormRole(in.RoleKey), Capitalizable: in.Capitalizable, Text: presentOrNil(in.Text), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.create", EntityType: "work_log", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, workLogAudit{ElementID: el.ID, MemberID: in.MemberID, Minutes: minutes}); err != nil {
		return nil, err
	}
	if _, err := s.recompute(ctx, tx, actor, workLogScope{ids: []string{id}}); err != nil {
		return nil, err
	}
	logs, err := s.WorkLogs(ctx, tx, actor, WorkLogFilter{Element: el.ID, From: in.WorkDate, To: in.WorkDate})
	if err != nil {
		return nil, err
	}
	for i := range logs {
		if logs[i].ID == id {
			return &logs[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// DeleteWorkLog elimina una registrazione di ore; serve il permesso di scrittura sulla finanza, ErrNotFound se non esiste.
func (s *Service) DeleteWorkLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	elementID, err := allocsql.New(tx).DeleteWorkLog(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.delete", EntityType: "work_log", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, workLogDeleteAudit{ElementID: elementID})
}

// NormRole riporta la chiave di un ruolo alla forma con cui si confronta; nil se è vuota.
func NormRole(r *string) *string {
	if r == nil {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(*r))
	if v == "" {
		return nil
	}
	return &v
}

// workLogScope seleziona le ore da ricalcolare; vuoto = tutte.
type workLogScope struct {
	ids       []string
	memberIDs []string
	roles     []string
	all       bool
}

// Recompute ricalcola i costi di tutte le ore (dopo modifiche ai cambi o alle impostazioni).
func (s *Service) Recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor) (RecomputeResult, error) {
	if err := requireWrite(actor); err != nil {
		return RecomputeResult{}, err
	}
	res, err := s.recompute(ctx, tx, actor, workLogScope{all: true})
	if err != nil {
		return res, err
	}
	return res, audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.recompute", EntityType: "work_log", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, recomputeAudit(res))
}

// RecomputeFor ricalcola le ore delle persone e dei ruoli di cui è cambiata la tariffa.
func (s *Service) RecomputeFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberIDs, roles []string) error {
	_, err := s.recompute(ctx, tx, actor, workLogScope{memberIDs: memberIDs, roles: roles})
	return err
}

// RecomputeResult è l'esito di un ricalcolo del costo delle ore: quante hanno un costo e quante restano senza tariffa o senza cambio.
type RecomputeResult struct {
	Costed      int64 `json:"costed"`       // ore con un costo
	WithoutRate int64 `json:"without_rate"` // ore senza tariffa valida (o senza cambio)
}

// RecostPreview dice che cosa cambierebbe ricalcolando adesso il costo delle ore: le ore che cambiano costo, quelle che restano senza, la
// loro spesa prima e dopo e i periodi già chiusi che ne cambierebbero.
type RecostPreview struct {
	ChangedHours  float64  `json:"changed_hours"`
	UncostedHours float64  `json:"uncosted_hours"`
	BeforeCents   int64    `json:"before_cents"`
	AfterCents    int64    `json:"after_cents"`
	ClosedPeriods []string `json:"closed_periods"`
}

// PreviewRecompute è l'anteprima di Recompute o, con una tariffa, quella della sua eliminazione. Non scrive.
func (s *Service) PreviewRecompute(ctx context.Context, tx pgx.Tx, actor engine.Actor, withoutRate string) (*RecostPreview, error) {
	if err := requireReadWrite(actor); err != nil {
		return nil, err
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	in := allocsql.RecostPreviewParams{AllLogs: withoutRate == "", WithoutRate: sqlval.OptionalString(withoutRate), BaseCurrency: base}
	if withoutRate != "" {
		h, err := q.RateHolder(ctx, withoutRate)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		in.MemberID, in.RoleKey = h.MemberID, h.RoleKey
	}
	r, err := q.RecostPreview(ctx, in)
	return &RecostPreview{ChangedHours: float64(r.ChangedMinutes) / 60, UncostedHours: float64(r.UncostedMinutes) / 60,
		BeforeCents: r.BeforeCents, AfterCents: r.AfterCents, ClosedPeriods: r.ClosedPeriods}, err
}

// recompute calcola le voci di costo delle ore, in un'unica istruzione per tutte:
// tariffa della persona valida alla data se c'è, altrimenti quella del ruolo con cui si è
// lavorato; importo = minuti × tariffa / 60, convertito con il cambio del giorno. Le ore
// senza tariffa (o senza cambio) restano senza costo e la voce eventuale si toglie.
func (s *Service) recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc workLogScope) (RecomputeResult, error) {
	var res RecomputeResult
	if !sc.all && len(sc.ids) == 0 && len(sc.memberIDs) == 0 && len(sc.roles) == 0 {
		return res, nil
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return res, err
	}
	if st.LaborCategoryID == nil {
		return res, engine.Required("labor_category_id", "manca la categoria dei costi delle ore nelle impostazioni")
	}
	q := allocsql.New(tx)
	touched, err := q.UpsertWorkLogCosts(ctx, allocsql.UpsertWorkLogCostsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles, AllLogs: sc.all,
		BaseCurrency: st.BaseCurrency, LaborCategoryID: *st.LaborCategoryID, ActorID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return res, fmt.Errorf("calcolo dei costi delle ore: %w", err)
	}
	// Ore che non hanno più una tariffa (o un cambio): la voce si toglie.
	if err := q.DeleteUncostedWorkLogs(ctx, allocsql.DeleteUncostedWorkLogsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles,
		AllLogs: sc.all, BaseCurrency: st.BaseCurrency}); err != nil {
		return res, err
	}
	counts, err := q.WorkLogCostCounts(ctx, allocsql.WorkLogCostCountsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles, AllLogs: sc.all})
	if err != nil {
		return res, err
	}
	res.Costed, res.WithoutRate = counts.Costed, counts.WithoutRate
	// Le ore diventano costo: lo sforamento del budget si segnala, una volta per elemento toccato.
	done := map[string]bool{}
	for _, id := range touched {
		if done[id] {
			continue
		}
		done[id] = true
		if _, err := s.noteOverrun(ctx, tx, actor, id); err != nil {
			return res, err
		}
	}
	return res, nil
}

// closedPeriodOn: il nome del periodo di budget chiuso in cui cade la data, o "" se non ce n'è.
func closedPeriodOn(ctx context.Context, tx pgx.Tx, d time.Time) (string, error) {
	name, err := allocsql.New(tx).ClosedPeriodOn(ctx, d)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func periodClosedErr(period string) error {
	return engine.InvalidParams("validation.finance.cost_period_closed", "entry_date", map[string]any{"period": period},
		"la data cade nel periodo %s, già chiuso: riapri il periodo o usa una data successiva", period)
}
