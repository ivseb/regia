// Package finance è il modulo budget e costi del demand (docs/development/demand.md):
// esercizi, categorie e fonti di finanziamento, versioni del budget con
// approvazione, trasferimenti motivati, voci di costo manuali e importate da CSV, ore per
// tariffe, valute con cambi storici, totali per richiesta ed earned value opzionale.
//
// Riservatezza: tariffe e singole voci di costo stanno in tabelle
// con la policy RLS restrittiva finance_only. Le funzioni che le toccano lavorano in una
// transazione aperta con db.TenantOpts{Finance: true}, che l'API apre solo dopo il
// controllo di finance.read; senza, la RLS non restituisce nulla. Chi non ha il permesso
// vede soltanto gli aggregati (cost_rollups, totali del budget).
package finance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/importcosts"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/rbac"
)

// Chiavi delle politiche di approvazione (approval_policies.stage) usate dal modulo.
const (
	PolicyBudget   = "@budget"
	PolicyTransfer = "@budget_transfer"
	subjectBudget  = "budget"
	subjectTrans   = "budget_transfer"
	requestType    = "business_request"
	projectType    = "project"
)

// Service gestisce il denaro: esercizi, categorie, budget e trasferimenti, budget gerarchico per periodi, costi, ore e tariffe, earned value.
// Changed, se impostata, è chiamata quando cambia il budget in vigore di un elemento.
type Service struct {
	eng *engine.Service
	ap  *approval.Service
	// Changed, se impostata, riceve l'elemento il cui budget in vigore è cambiato (versione
	// approvata, previsione pubblicata, trasferimento approvato): il modulo dei progetti la usa per
	// confrontare il budget con la baseline e aprire la change request oltre la tolleranza.
	Changed func(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) error
	// WaitsFor, se impostata, dice quale campagna tiene ferma l'approvazione del primo budget di una richiesta per
	// quell'esercizio (nil = nessuna).
	WaitsFor func(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*Waiting, error)
	// DecidedBy, se impostata, dice che cosa ha deciso per quella richiesta la campagna chiusa dell'esercizio (nil = niente).
	DecidedBy func(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*Decided, error)
	// EstimateBehind, se impostata, dà la stima su cui si regge un budget di quell'importo (nil = non c'è).
	EstimateBehind func(ctx context.Context, tx pgx.Tx, elementID string, cents int64) (*EstimateBehind, error)
	// OnSpend, se impostata, guarda i totali di un lavoro dopo ogni spesa registrata; il primo id è quello del lavoro.
	OnSpend func(ctx context.Context, tx pgx.Tx, ids []string, t *Totals) error
	// Asks, se impostata, segue le versioni nate da una domanda di soldi in più (pacchetto asks).
	Asks AskFollower
}

// AskFollower segue una versione del budget dall'invio alla decisione.
type AskFollower interface {
	// Follows: la versione nasce da una domanda, e com'è finita lo dice l'avviso della domanda.
	Follows(ctx context.Context, tx pgx.Tx, budgetID string) (bool, error)
	// Submitting: la versione sta per partire, prima che si scelga chi la firma.
	Submitting(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Budget) error
	// Submitted: la versione aspetta la firma.
	Submitted(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID, requestID string) error
	// Decided: la versione è stata approvata, respinta, rinviata o ritirata; vero se nasceva da una domanda, e allora chi la
	// aspettava è già avvisato.
	Decided(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID, outcome, comment string) (bool, error)
}

// Decided è l'esito della richiesta nella campagna dell'anno: chi scrive il budget parte da qui, e chi firma vede se chiede
// di più.
type Decided struct {
	CampaignID string `json:"campaign_id"`
	Campaign   string `json:"campaign"`
	// FundID: i soldi in gara erano di questo fondo; vuoto = tutto il budget dell'anno.
	FundID string `json:"fund_id"`
	// Inside: falso se la richiesta è rimasta fuori; allora gli importi decisi sono zero.
	Inside      bool   `json:"inside"`
	AmountCents int64  `json:"amount_cents"`
	LaterCents  int64  `json:"later_cents"`
	AskedCents  int64  `json:"asked_cents"`
	Note        string `json:"note"`
	// Approved: la campagna è stata approvata tutta insieme, e fino agli importi decisi non serve un'altra firma.
	Approved     bool   `json:"approved"`
	ApprovedNote string `json:"-"`
	ApprovedBy   string `json:"-"`
}

// decided vale solo per il primo budget, finché non è approvato: dopo parla il budget in vigore.
func (s *Service) decided(ctx context.Context, tx pgx.Tx, kind, status, elementID, fiscalYearID string) (*Decided, error) {
	if s.DecidedBy == nil || kind != "requested" || (status != "draft" && status != "submitted") {
		return nil, nil
	}
	return s.DecidedBy(ctx, tx, elementID, fiscalYearID)
}

// Waiting è la campagna di cui il budget aspetta la chiusura: prima di allora le richieste dell'anno si confrontano.
type Waiting struct {
	CampaignID string `json:"campaign_id"`
	Campaign   string `json:"campaign"`
	// FundID: la gara è solo per i soldi di questo fondo; un budget pagato da altri non aspetta.
	FundID string `json:"fund_id"`
	// OthersCents: quanto chiedono le altre richieste in gara per gli stessi soldi.
	OthersCents int64 `json:"others_cents"`
	// InApproval: la campagna è chiusa e aspetta una decisione sola per tutte le sue richieste.
	InApproval bool `json:"in_approval"`
}

// waiting vale solo per il primo budget: la revisione di uno già approvato e la previsione non sono in gara.
func (s *Service) waiting(ctx context.Context, tx pgx.Tx, kind, elementID, fiscalYearID string) (*Waiting, error) {
	if s.WaitsFor == nil || kind != "requested" {
		return nil, nil
	}
	return s.WaitsFor(ctx, tx, elementID, fiscalYearID)
}

// changed avvisa chi segue i budget (se c'è qualcuno).
func (s *Service) changed(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) error {
	if s.Changed == nil {
		return nil
	}
	return s.Changed(ctx, tx, actor, elementID)
}

// New crea il servizio senza registrare reazioni (per il job giornaliero).
func New(eng *engine.Service, ap *approval.Service) *Service { return &Service{eng: eng, ap: ap} }

// Register crea il servizio e lo collega ai motori: esito delle approvazioni di budget e
// trasferimenti, fatti per le condizioni di processo.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := New(eng, ap)
	ap.OnClose(subjectBudget, s.closeBudget)
	ap.OnClose(subjectTrans, s.closeTransfer)
	// Chi ha preparato il budget non lo approva, nemmeno da sostituto (approval.RegisterPreparers).
	approval.RegisterPreparers(subjectBudget, `select b.created_by from budgets b where b.approval_request_id = rq.id`)
	ap.Together(s.togetherNote)
	eng.Facts(requestType, s.facts)
	eng.OnTransition(s.afterTransition) // un lavoro annullato lascia liberi i suoi soldi (release.go)
	eng.OnCorrected(s.afterTransition)  // chi riparte con «Correggi la fase» li riprende
	notices := workmoney.Source{Read: WithFinance, WouldLose: s.wouldLose}.Notices
	eng.OnTransitionWarning(func(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
		if el.TypeKey != requestType && el.TypeKey != projectType {
			return nil, nil
		}
		return notices(ctx, tx, el, step)
	})
	return s
}

// facts espone alle condizioni (gate, regole) il budget approvato, il consuntivo e il
// consumo in percentuale. Sono aggregati: nessun dato riservato.
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	row, err := structuresql.New(tx).BudgetFacts(ctx, el.ID)
	if err != nil {
		return err
	}
	budget, actual := row.Budget, row.Actual
	f.Set("approved_budget", float64(budget)/100)
	f.Set("actual", float64(actual)/100)
	if budget > 0 {
		f.Set("budget_consumption", float64(actual)*100/float64(budget))
	}
	return nil
}

// CanRead dice se l'attore vede tariffe e singole voci (e quindi se aprire app.finance).
func CanRead(a engine.Actor) bool { return a.Has(rbac.FinanceRead) }

// CanGovern dice se l'attore governa il budget: chi gestisce budget e plafond (finance.write) e chi amministra
// l'organizzazione, che passa sempre. Lo usano gli altri moduli per ciò che decide chi governa il budget (le
// tranche sbloccate di un progetto).
func CanGovern(a engine.Actor) bool { return a.Has(rbac.FinanceWrite) || a.Has(rbac.TenantAdmin) }

func requireRead(a engine.Actor) error {
	if !a.Has(rbac.FinanceRead) {
		return engine.ErrForbidden
	}
	return nil
}

func requireWrite(a engine.Actor) error {
	if !a.Has(rbac.FinanceWrite) {
		return engine.ErrForbidden
	}
	return nil
}

func nullablePtr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func dateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.Format(time.DateOnly)
	return &v
}

func parseDate(field, v string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return time.Time{}, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return t, nil
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func monthEnd(t time.Time) time.Time { return monthStart(t).AddDate(0, 1, -1) }

// BaseCurrency è la valuta base del tenant (tenants.base_currency, scelta alla creazione).
func BaseCurrency(ctx context.Context, tx pgx.Tx) (string, error) {
	return structuresql.New(tx).BaseCurrency(ctx)
}

// NormCurrency legge il codice di una valuta; vuoto = base.
func NormCurrency(c, base string) (string, error) {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return base, nil
	}
	if len(c) != 3 || strings.Trim(c, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return "", engine.InvalidValue("currency", "valuta non valida (codice ISO a tre lettere)")
	}
	return c, nil
}

// ErrNoRate: manca il cambio di una valuta per la data.
var ErrNoRate = importcosts.ErrNoRate

// convert porta un importo nella valuta base con il cambio valido alla data (l'ultimo
// con valid_on non successivo). Restituisce l'importo convertito e il cambio usato.
func convert(ctx context.Context, tx pgx.Tx, amount int64, currency, base string, on time.Time) (int64, string, error) {
	if currency == base {
		return amount, "1", nil
	}
	row, err := structuresql.New(tx).ConvertAmount(ctx, structuresql.ConvertAmountParams{Amount: amount, Currency: currency, OnDate: on})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", fmt.Errorf("%w: %s al %s", ErrNoRate, currency, on.Format("02/01/2006"))
	}
	return row.Converted, row.Rate, err
}
