// Package todo raccoglie le letture della pagina «Da fare»: il contesto delle decisioni, gli impatti dei team,
// le settimane di tempo, le scadenze e le voci delle sezioni. Le regole su chi decide stanno nel nucleo;
// qui solo le query che riempiono le schede.
package todo

import (
	"time"

	"regia/internal/engine"
	"regia/internal/engine/approval"
)

// Decision è una decisione che aspetta la persona (approvazione) con il contesto che serve per decidere senza
// aprire la scheda; per le richieste punteggio, posizione in graduatoria, budget e cosa manca.
type Decision struct {
	approval.InboxItem
	Subject string `json:"subject"`
	Type    string `json:"type"`
	Body    string `json:"body,omitempty"`
	// Contesto di una richiesta: punteggio, posizione in graduatoria, budget, cosa manca.
	IsRequest       bool     `json:"is_request"`
	Score           *float64 `json:"score"`
	Position        *int     `json:"position"`
	RankTotal       int      `json:"rank_total"`
	Funded          *bool    `json:"funded"`
	CumulativeCents *int64   `json:"cumulative_cents"`
	BudgetCents     *int64   `json:"budget_cents"`
	Mandatory       bool     `json:"mandatory"`
	// Race: che cosa ha dato alla richiesta la campagna che decide chi entra.
	Race                 *DecisionRace `json:"race,omitempty"`
	ReviewsOpen          int           `json:"reviews_open"`
	ReviewsMandatoryOpen int           `json:"reviews_mandatory_open"`
	RequirementsToAccept int           `json:"requirements_to_accept"`
	// Dove va l'elemento a seconda dell'esito (fasi d'arrivo della regola con cui si è aperta la richiesta; vuoto se
	// l'esito non sposta la fase): l'interfaccia lo dice sotto la motivazione.
	ToApprove string `json:"to_approve,omitempty"`
	ToReject  string `json:"to_reject,omitempty"`
	ToDefer   string `json:"to_defer,omitempty"`
	// Context: per override del gate e deroghe ai requisiti, i dati per decidere senza aprire altro.
	Context *Context `json:"context,omitempty"`
	// Summary: l'inizio della descrizione, perché la scheda dica di cosa si tratta.
	Summary string `json:"summary,omitempty"`
	// Change: per una change request di progetto, che cosa si chiede e perché.
	Change *Change `json:"change,omitempty"`
	// VulnException: per un'eccezione su vulnerabilità, che cosa si chiede di non correggere e perché.
	VulnException *VulnException `json:"vuln_exception,omitempty"`
}

// VulnException è il contenuto di un'eccezione da decidere: motivo, misure, fino a quando
// e le vulnerabilità coinvolte (le prime, con il totale).
type VulnException struct {
	Code         string       `json:"code"`
	Reason       string       `json:"reason"`
	Compensating string       `json:"compensating"`
	Until        string       `json:"until"`
	RequestedBy  string       `json:"requested_by"`
	Total        int          `json:"total"`
	Findings     []ExcFinding `json:"findings"`
}

// ExcFinding è una vulnerabilità (CVE, pacchetto e gravità) citata in una richiesta di eccezione da decidere.
type ExcFinding struct {
	ID       string `json:"id"`
	CVE      string `json:"cve"`
	Package  string `json:"package"`
	Severity string `json:"severity"`
}

// Change è il contenuto di una change request da decidere: il motivo e, se li cambia,
// la scadenza e il budget proposti accanto a quelli in vigore.
type Change struct {
	Reason              string  `json:"reason"`
	ProposedEnd         *string `json:"proposed_end"`
	CurrentTarget       *string `json:"current_target"`
	ProposedBudgetCents *int64  `json:"proposed_budget_cents"`
	CurrentBudgetCents  *int64  `json:"current_budget_cents"`
}

// Transition è un passaggio di stato che «Da fare» offre su una voce, con le stesse regole della scheda: se è
// in avanti, se chiede un commento, cosa lo blocca e i controlli (gate) non superati o da confermare.
type Transition struct {
	To              string   `json:"to"`
	Label           string   `json:"label"`
	Forward         bool     `json:"forward"`
	CommentRequired bool     `json:"comment_required"`
	Blocked         []string `json:"blocked"`
	// Confirm: il passaggio importante chiede conferma (start, close, cancel, reject), come nella scheda.
	Confirm string `json:"confirm,omitempty"`
	// Gates: i controlli non superati, con il rimedio, e quelli che chiedono conferma (warning, per
	// esempio il budget non approvato all'avvio): «Da fare» chiede la stessa conferma della scheda.
	Gates []engine.GateResult `json:"gates,omitempty"`
}

// Impact è un impatto assegnato a un team, da prendere in carico, con la richiesta d'origine e la stima in
// giorni.
type Impact struct {
	ID           string       `json:"id"`
	Key          string       `json:"key"`
	Title        string       `json:"title"`
	State        string       `json:"state"`
	RequestKey   string       `json:"request_key"`
	RequestTitle string       `json:"request_title"`
	Application  string       `json:"application"`
	ChangeKind   string       `json:"change_kind"`
	TeamID       *string      `json:"team_id"`
	Team         *string      `json:"team"`
	EffortDays   *float64     `json:"effort_days"`
	From         *string      `json:"from"`
	To           *string      `json:"to"`
	CanEstimate  bool         `json:"can_estimate"`
	Transitions  []Transition `json:"transitions"`
	// Capacità del team nelle settimane dell'impatto (o nelle prossime quattro, senza date).
	CapacityDays *float64 `json:"capacity_days"`
	LoadDays     *float64 `json:"load_days"`
	FreeDays     *float64 `json:"free_days"`
	Weeks        int      `json:"weeks"`
}

// Week è una settimana di tempo da inviare, da approvare o con una correzione richiesta (Kind: submit,
// approve, correction); Minutes è il totale in minuti.
type Week struct {
	// submit | approve | correction (settimana approvata di cui la persona chiede la correzione:
	// si riapre o si lascia chiusa, come in /time; non è una settimana da approvare).
	Kind    string `json:"kind"`
	Reason  string `json:"reason,omitempty"` // solo per correction: il motivo della richiesta
	Week    string `json:"week"`
	Minutes int    `json:"minutes"`
	// Solo per approve: chi ha inviato la settimana.
	MemberID string `json:"member_id,omitempty"`
	Member   string `json:"member,omitempty"`
	// Solo per approve: minuti per giorno (lunedì…domenica), per il dettaglio in linea.
	Days []int `json:"days,omitempty"`
}

// Report è uno status report atteso o in bozza per una richiesta, con la scadenza.
type Report struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Due   string `json:"due"`
	Late  bool   `json:"late"`
	Draft bool   `json:"draft"`
}

// Meeting è una seduta in «Da fare», con data e ora e l'organo che la tiene.
type Meeting struct {
	At    time.Time `json:"at"`
	Body  string    `json:"body"`
	Title string    `json:"title"`
}

// Context: che cosa si decide in un override del gate o in una deroga a un requisito. Prima la
// decisione rapida in «Da fare» mostrava il solo titolo.
type Context struct {
	RequestedBy  string `json:"requested_by,omitempty"`
	Application  string `json:"application,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Version      string `json:"version,omitempty"`
	Hours        int    `json:"hours,omitempty"`
	Requirement  string `json:"requirement,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Compensating string `json:"compensating,omitempty"`
	Until        string `json:"until,omitempty"`
	// Cancello di fase: la fase, quella che segue e i documenti che il piano chiede in questa.
	Phase     string        `json:"phase,omitempty"`
	NextPhase string        `json:"next_phase,omitempty"`
	Documents []ContextDocs `json:"documents,omitempty"`
}

// ContextDocs è un documento citato nel contesto di una decisione, con l'esito della sua approvazione.
type ContextDocs struct {
	Title    string `json:"title"`
	Approved bool   `json:"approved"`
}

// AskedQuestion è una domanda che aspetta una risposta, con chi l'ha fatta.
type AskedQuestion struct {
	Question string `json:"question"`
	By       string `json:"by,omitempty"`
}

// Item è una voce di «Da fare»: la sua natura (Kind), l'elemento, il contesto, la scadenza e le azioni
// possibili. Non tutti i campi valgono per ogni Kind.
type Item struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Key   string `json:"key,omitempty"`
	Title string `json:"title"`
	// Contesto: progetto, ciclo, applicazione, controllo, schema della notifica…
	Context    string `json:"context,omitempty"`
	ContextKey string `json:"context_key,omitempty"`
	ContextID  string `json:"context_id,omitempty"`
	// Parent: il work package del SAL o del deliverable.
	Parent    string `json:"parent,omitempty"`
	ParentKey string `json:"parent_key,omitempty"`
	State     string `json:"state,omitempty"`
	// Due: scadenza (AAAA-MM-GG o data e ora); Late: passata.
	Due      string      `json:"due,omitempty"`
	Late     bool        `json:"late"`
	Note     string      `json:"note,omitempty"`
	By       string      `json:"by,omitempty"`
	Since    *time.Time  `json:"since,omitempty"`
	Percent  *float64    `json:"percent,omitempty"`
	Amount   *int64      `json:"amount_cents,omitempty"`
	Severity string      `json:"severity,omitempty"`
	Resume   bool        `json:"resume,omitempty"`
	Step     *Transition `json:"step,omitempty"`
	// EstimateWaits: prima del budget che manca c'è la stima da chiudere, e questo è chi la verifica o decide su quella proposta.
	EstimateWaits string `json:"estimate_waits,omitempty"`
	// Questions: le domande aperte della richiesta affidate a chi guarda (question_answer).
	Questions []AskedQuestion `json:"questions,omitempty"`
	// Assignee: a chi è rivolta la richiesta dell'auditor seguita in sola lettura (audit_watch).
	Assignee string `json:"assignee,omitempty"`
	// RemindedAt: l'ultimo sollecito della richiesta (voce «In attesa di altri»).
	RemindedAt *time.Time `json:"reminded_at,omitempty"`
	// Fallback: la voce arriva all'amministratore perché nessuno ha il permesso di suo (who_does_what.go):
	// è la chiave dell'azione di «Chi fa cosa» (continuity_approve, grc_admin), per dire quale ruolo manca.
	Fallback string `json:"fallback,omitempty"`
	// Blocked: perché la voce è ferma (money_ask).
	Blocked *Blocked `json:"blocked,omitempty"`
	// Days: i giorni in più da mettere nel piano (plan_days).
	Days int `json:"days,omitempty"`
	// Unattended: il passaggio spetta a un gruppo vuoto, quindi la voce arriva a chi amministra.
	Unattended bool `json:"unattended,omitempty"`
}

// DecisionRace è l'esito della richiesta nella campagna; con Open gli importi sono ancora proposte.
type DecisionRace struct {
	Campaign    string `json:"campaign"`
	Open        bool   `json:"open"`
	Inside      bool   `json:"inside"`
	AmountCents int64  `json:"amount_cents"`
	AskedCents  int64  `json:"asked_cents"`
	Note        string `json:"note,omitempty"`
}
