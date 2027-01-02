package approval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
)

// Policy è il contenuto di approval_policies.rules.
type Policy struct {
	// Outcomes: stato di arrivo per ogni esito.
	Outcomes struct {
		Approve string `json:"approve"`
		Reject  string `json:"reject"`
		Defer   string `json:"defer"`
	} `json:"outcomes"`
	// Rules: vince la prima la cui condizione è vera.
	Rules []Rule `json:"rules"`
	// DueDays: giorni lavorativi entro cui decidere (0 = nessuna scadenza; reminders.go).
	DueDays int `json:"due_days,omitempty"`
}

// Rule è una regola dell'iter: se When è vero per i fatti dell'elemento, si seguono i Steps in sequenza. Tra le regole di una policy vale la prima che corrisponde.
type Rule struct {
	When  When   `json:"when"`
	Steps []Step `json:"steps"`
	// Automatic: la scelta «nessuna firma» (solo per i cancelli di fase del progetto): la regola non ha passi e il
	// cancello si apre da solo. È una scelta scritta, così una regola lasciata vuota per sbaglio resta un errore.
	Automatic bool `json:"automatic,omitempty"`
}

// When: condizioni sui fatti dell'elemento. Importi in centesimi.
type When struct {
	AmountLTE *int64 `json:"amount_lte,omitempty"`
	AmountGT  *int64 `json:"amount_gt,omitempty"`
	Driver    string `json:"driver,omitempty"`
	// RiskLTE e RiskGT: soglie sul punteggio di rischio (deroghe ai requisiti, passo 6).
	RiskLTE *int `json:"risk_lte,omitempty"`
	RiskGT  *int `json:"risk_gt,omitempty"`
	// If: condizione libera sui fatti dell'elemento, nel linguaggio delle regole di processo
	// (es. «dimensione: grande», «metodologia: correttivo»). Si combina con le altre chiavi: tutte vere.
	If string `json:"if,omitempty"`
}

// Step: gli approvatori di un passo decidono in parallelo; i passi vanno in sequenza.
type Step struct {
	Independent bool       `json:"independent,omitempty"`
	excluded    []string   // persone che hanno eseguito il lavoro all'apertura del passo, mai ricevute dal client
	Approvers   []Approver `json:"approvers"`
	// Mode: «all» = devono firmare tutti (ogni titolare del ruolo o membro del gruppo), «any» = ne basta
	// uno (la prima firma chiude il passo). Vuoto = come «all» all'apertura di una richiesta nuova; le richieste
	// già aperte senza modalità si chiudono come prima, con una firma.
	Mode string `json:"mode,omitempty"`
}

const (
	// ModeAll: il passo si chiude quando firmano tutti i titolari (ogni persona del ruolo o del gruppo).
	ModeAll = "all"
	// ModeAny: al passo basta una firma, e la prima lo chiude.
	ModeAny = "any"
)

// stepMode: la modalità che una richiesta nuova registra sul passo.
func stepMode(st Step) string {
	if st.Mode == ModeAny {
		return ModeAny
	}
	return ModeAll
}

// Approver indica chi firma un passo, con uno solo dei criteri: ruolo sull'elemento, organo di governo, persona precisa o gruppo dell'organizzazione.
type Approver struct {
	Role   string `json:"role,omitempty"`   // ruolo stakeholder sull'elemento
	Body   string `json:"body,omitempty"`   // id dell'organo di governance o, come prima, il suo tipo (bodies.go)
	Member string `json:"member,omitempty"` // membro preciso
	Group  string `json:"group,omitempty"`  // id di un gruppo dell'organizzazione: decide chi ne è membro
}

// Facts sono i dati dell'elemento usati dalle condizioni; li fornisce il modulo di dominio.
type Facts struct {
	PhaseID     string // solo cancelli di progetto, mai visibile nel linguaggio delle condizioni
	AmountCents *int64
	Driver      string
	// Risk: punteggio del rischio residuo (deroghe), per le soglie risk_lte e risk_gt.
	Risk *int
	// Extra: dati della richiesta, non dell'elemento ancorato (per esempio la classe e il rinnovo di una deroga),
	// uniti ai fatti dell'elemento nella valutazione della condizione libera (When.If). Le chiavi si scrivono come
	// i fatti: minuscole, senza spazi.
	Extra map[string]any
}

// FactsFunc calcola i fatti di un elemento (importo, motivazione, rischio) che le regole di approvazione confrontano con le soglie. Ogni modulo ne registra una per il suo tipo con Service.Facts.
type FactsFunc func(ctx context.Context, tx pgx.Tx, el *engine.Element) (Facts, error)

// Service gestisce le richieste di approvazione: le apre quando una transizione lo chiede, raccoglie le decisioni passo per passo, solleciti e ritiri, e alla chiusura cambia lo stato dell'elemento oppure avvisa il modulo che ha registrato il soggetto (budget, trasferimenti). Guard, se presente, controlla il perimetro del soggetto prima di ogni firma favorevole.
type Service struct {
	// Guard verifica il perimetro del soggetto prima di ogni firma favorevole.
	Guard func(context.Context, pgx.Tx, string, string) error
	eng   *engine.Service
	facts map[string]FactsFunc // per modulo del tipo, es. "strategy"
	// closers: reazioni alla chiusura delle richieste con un soggetto diverso dallo
	// stage-gate (budget, trasferimenti), al posto del cambio di stato dell'elemento.
	closers map[string]CloseFunc
	// separate: soggetti in cui chi ha chiesto l'approvazione non può deciderla
	// (separazione dei compiti, es. le deroghe ai requisiti).
	separate map[string]bool
	// together: se la richiesta di un processo che si apre si approva già insieme a un'altra catena
	// (il budget, single_chain.go); restituisce la nota da scrivere, vuota se la richiesta segue la sua strada.
	together TogetherFunc
	// elsewhere: se il passaggio che chiede un'approvazione è già stato deciso insieme ad altri (decided_elsewhere.go).
	elsewhere DecidedFunc
	// opened: reazioni all'apertura di una richiesta con passi assegnati a organi (l'ordine del giorno
	// composto, governance/agenda.go).
	opened []OpenedFunc
}

// OpenedFunc reagisce all'apertura di una richiesta con almeno un passo assegnato a un organo: riceve
// l'elemento e gli id degli organi, nella stessa transazione.
type OpenedFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, requestID string, bodyIDs []string) error

// OnOpened registra una reazione all'apertura di una richiesta con passi di un organo.
func (s *Service) OnOpened(fn OpenedFunc) { s.opened = append(s.opened, fn) }

// CloseFunc reagisce all'esito (approved, approved_with_conditions, rejected, deferred)
// di una richiesta di approvazione, nella stessa transazione della decisione.
type CloseFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error

// Register collega il motore di approvazione al motore degli elementi.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng, facts: map[string]FactsFunc{}, closers: map[string]CloseFunc{}, separate: map[string]bool{}}
	eng.OnTransition(s.onTransition)
	return s
}

// Facts registra il fornitore di fatti per un tipo di elemento.
func (s *Service) Facts(typeKey string, fn FactsFunc) { s.facts[typeKey] = fn }

// OnClose registra la reazione alla chiusura delle richieste di un soggetto (es. "budget").
func (s *Service) OnClose(subject string, fn CloseFunc) { s.closers[subject] = fn }

// SeparateRequester impone la separazione dei compiti per un soggetto: chi ha chiesto
// l'approvazione non può decidere nessun passo, nemmeno per delega o tramite il gruppo. Con la
// separazione dei passi (mayDecideWhy) la regola vale ormai per ogni soggetto; resta per la
// riassegnazione e per le decisioni registrate in seduta.
func (s *Service) SeparateRequester(subject string) { s.separate[subject] = true }

var (
	// ErrNotPending: la richiesta o il passo sono già stati decisi, ritirati o chiusi.
	ErrNotPending = errors.New("la decisione è già stata presa")
	// ErrNotYourTurn: si decide un passo non ancora attivo, perché il precedente non è chiuso.
	ErrNotYourTurn = errors.New("questo passo non è ancora attivo: si attende il passo precedente")
	// ErrSelfApproval: separazione dei compiti, chi ha chiesto non decide.
	ErrSelfApproval = fmt.Errorf("%w: chi ha chiesto l'approvazione non può deciderla (separazione dei compiti)", engine.ErrForbidden)
	// ErrOwnRequest: separazione dei compiti, chi ha aperto la richiesta non la approva e non ne approva il budget.
	ErrOwnRequest = fmt.Errorf("%w: chi ha aperto la richiesta non può approvarla (separazione dei compiti)", engine.ErrForbidden)
	// ErrOtherStep: separazione dei passi, chi ha deciso un passo non ne decide un altro della stessa richiesta.
	ErrOtherStep = fmt.Errorf("%w: hai già deciso un altro passo di questa approvazione: questo lo decidono gli altri del passo o il loro sostituto", engine.ErrForbidden)
)

func (s *Service) onTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Transition.Approval == "" {
		return nil
	}
	return s.open(ctx, tx, ev)
}

// policyFor trova la politica attiva per la fase (o la chiave) e il tipo dell'elemento; nil se non c'è.
func policyFor(ctx context.Context, tx pgx.Tx, stage, typeID string) (string, *Policy, error) {
	row, err := approvalsql.New(tx).PolicyForStage(ctx, approvalsql.PolicyForStageParams{Stage: stage, TypeID: typeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var p Policy
	if err := json.Unmarshal(row.Rules, &p); err != nil {
		return "", nil, err
	}
	return row.ID, &p, nil
}
