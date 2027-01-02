package portal

import (
	"time"
)

// PortalRequest è la richiesta vista dal richiedente.
type PortalRequest struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	TypeName    string     `json:"type_name"`
	Phase       string     `json:"phase"`
	Category    string     `json:"category"`
	Text        string     `json:"text"`
	Path        []PathStep `json:"path"`
	// Outcome: come è finita una richiesta chiusa o respinta (in quale fase, quando, per mano di chi, con quale motivo).
	Outcome *Outcome `json:"outcome,omitempty"`
	// Campaign: che cosa le ha dato la campagna chiusa in cui era; la riempie l'API, che conosce le campagne.
	Campaign *CampaignResult `json:"campaign,omitempty"`
	// Delivered: cosa è stato consegnato (progetto, rilascio e data in produzione), per una richiesta conclusa.
	Delivered *Delivered `json:"delivered,omitempty"`
	// Project: il progetto nato dalla richiesta e il suo avanzamento (portal_project.go); assente se non c'è.
	Project *PortalProject `json:"project,omitempty"`
	// ContinuesIn: un'altra richiesta del richiedente la riprende («riproposta come DEM-19»).
	ContinuesIn *KeyTitle `json:"continues_in,omitempty"`
	NextStep    string    `json:"next_step"`
	// NextAsk: che cosa serve da chi guarda nel passo che viene.
	NextAsk    string   `json:"next_ask"`
	FollowedBy []Person `json:"followed_by"`
	// Asks: i documenti del progetto collegato che la persona scrive o approva.
	Asks []DocAsk `json:"asks"`
	// Clarifications: domande di chi la segue (aperte in cima) e le risposte; anche le domande dei rimandi in bozza.
	Clarifications []Clarification `json:"clarifications"`
	// CanAnswer: chi guarda è il richiedente e può rispondere alle domande aperte.
	CanAnswer bool `json:"can_answer"`
	// MyRole: il ruolo di chi guarda quando non è il richiedente (sponsor, referente): la pagina è di sola lettura.
	MyRole  string       `json:"my_role,omitempty"`
	Data    []LabelValue `json:"data"`
	Actions []Action     `json:"actions"` // passaggi che il richiedente può fare (invia, ritira)
	// Withdraw: «Non mi serve più» (ritiro subito o richiesta di chiusura).
	Withdraw *WithdrawInfo `json:"withdraw,omitempty"`
	// Returned: l'ultimo passaggio di fase con il commento di chi l'ha fatto (rimandata in bozza,
	// respinta, sospesa…): il richiedente sa che cosa correggere o perché.
	Returned *ReturnNote `json:"returned,omitempty"`
	// Edit: la richiesta è in bozza e il richiedente la modifica con il modulo del portale già compilato.
	Edit *PortalEdit `json:"edit,omitempty"`
	// Nudge: «Sollecita» chi la segue; assente se non c'è nessuno a cui scrivere.
	Nudge *NudgeInfo `json:"nudge,omitempty"`
	// SponsorNote: manca lo sponsor e chi lo indicherà.
	SponsorNote string    `json:"sponsor_note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ReturnNote è l'ultimo passaggio di fase con il suo commento.
type ReturnNote struct {
	Kind    string    `json:"kind"` // back: tornata in bozza; outcome: respinta, sospesa, ritirata…
	From    string    `json:"from"`
	To      string    `json:"to"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Comment string    `json:"comment"`
}

// PortalEdit è la richiesta in bozza nel formato del modulo del portale (come una bozza del wizard).
type PortalEdit struct {
	Entry string `json:"entry"`
	Title string `json:"title"`
	// Data: come la bozza del modulo (mappa perché contiene campi personalizzati).
	Data        map[string]any `json:"data"`
	Version     int            `json:"version"`
	SponsorName string         `json:"sponsor_name,omitempty"`
	// Sent: la richiesta è già stata inviata e non è ancora presa in carico: si corregge, non si reinvia.
	Sent bool `json:"sent,omitempty"`
}

// Outcome è l'ultimo passaggio di una richiesta conclusa (chiusa, respinta, ritirata).
type Outcome struct {
	From    string    `json:"from"`
	At      time.Time `json:"at"`
	By      string    `json:"by,omitempty"`
	Comment string    `json:"comment,omitempty"`
}

// KeyTitle è un elemento citato con chiave e titolo.
type KeyTitle struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Delivered: «Cosa è stato consegnato» di una richiesta conclusa.
type Delivered struct {
	Project    *KeyTitle  `json:"project,omitempty"`
	Release    string     `json:"release,omitempty"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
}

// PathStep è un passo del percorso di una richiesta mostrato al richiedente, con lo stato: done, current,
// stopped (la fase in cui una richiesta respinta si è fermata) o todo.
type PathStep struct {
	Name  string `json:"name"`
	State string `json:"state"` // done | current | stopped | todo (stopped: la fase in cui una richiesta respinta si è fermata)
	// At: per un passo fatto quando è stato completato, per quello corrente da quando c'è.
	At *time.Time `json:"at,omitempty"`
}

// Contact è una persona da cui farsi rispondere, con l'indirizzo se c'è.
type Contact struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// Person è una persona o un gruppo che segue la richiesta, col ruolo, da cui il richiedente può farsi
// rispondere.
type Person struct {
	Role string `json:"role"`
	Name string `json:"name"`
	// Contacts: la persona stessa o, se il ruolo è di un gruppo, alcune persone del gruppo da cui farsi rispondere.
	Contacts []Contact `json:"contacts"`
	Group    bool      `json:"group,omitempty"`
}

// DocAsk è un documento del progetto collegato che la persona scrive o approva («Cosa ti chiederemo»).
type DocAsk struct {
	Name         string `json:"name"`
	Project      string `json:"project"`
	Phase        string `json:"phase,omitempty"`
	Status       string `json:"status"` // pending | delivered | accepted
	Author       bool   `json:"author"`
	Approver     bool   `json:"approver"`
	PageKey      string `json:"page_key,omitempty"`
	PageState    string `json:"page_state,omitempty"`
	PageCategory string `json:"page_category,omitempty"`
}

// LabelValue è una riga etichetta e valore delle schede di sola lettura del portale.
type LabelValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Action è un passaggio di stato che il richiedente può fare dal portale. Blocked dice perché è spento e
// Missing quali campi obbligatori mancano; CommentRequired se serve un commento.
type Action struct {
	To              string `json:"to"`
	Label           string `json:"label"`
	CommentRequired bool   `json:"comment_required"`
	Blocked         string `json:"blocked,omitempty"`
	// Missing: i campi obbligatori che mancano per il passaggio: il portale li scrive sotto il pulsante spento.
	Missing []string `json:"missing,omitempty"`
}

// CampaignResult è l'esito di una richiesta in una campagna chiusa. Won: ottiene AmountCents
// nell'esercizio e LaterCents negli anni dopo; Note è che cosa resta fuori, o perché non ora.
type CampaignResult struct {
	Campaign    string `json:"campaign"`
	Won         bool   `json:"won"`
	AmountCents int64  `json:"amount_cents"`
	LaterCents  int64  `json:"later_cents"`
	AskedCents  int64  `json:"asked_cents"`
	Note        string `json:"note,omitempty"`
	// Waits e Approved: la campagna si approva tutta insieme, e quella decisione manca ancora o c'è già.
	Waits    bool `json:"waits,omitempty"`
	Approved bool `json:"approved,omitempty"`
}
