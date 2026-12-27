package approval

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/modules"
)

// StepView è un passo di approvazione da mostrare.
type StepView struct {
	Eligible   []string   `json:"eligible"`
	ID         string     `json:"id"`
	Ordinal    int        `json:"ordinal"`
	Approver   string     `json:"approver"` // descrizione: "Ruolo: sponsor", nome del membro o dell'organo
	Decision   string     `json:"decision"`
	Comment    *string    `json:"comment"`
	Conditions *string    `json:"conditions"`
	DecidedBy  *string    `json:"decided_by"`
	DecidedAt  *time.Time `json:"decided_at"`
	CanDecide  bool       `json:"can_decide"`
	// InlineDecision: si può decidere dall'elenco senza aprire il pacchetto. Per un passo di un
	// organo vale l'impostazione dell'organo; negli altri casi è sempre vero.
	InlineDecision bool `json:"inline_decision"`
	// CanReassign e Reassigned…: riassegnazione di un passo fermo (reassign.go, fillReassign).
	CanReassign bool `json:"can_reassign"`
	// CanRecompute: il passo chiede un ruolo e chi lo amministra può ricalcolare chi firma (signer_level.go).
	CanRecompute   bool       `json:"can_recompute"`
	ReassignedFrom *string    `json:"reassigned_from"` // chi decideva prima, come lo si leggeva
	ReassignedBy   *string    `json:"reassigned_by"`   // nome di chi l'ha riassegnato
	ReassignedAt   *time.Time `json:"reassigned_at"`
	ReassignReason *string    `json:"reassign_reason"`
	// OnBehalfOf: nome di chi l'attore sostituisce, se può decidere il passo solo per sostituzione.
	OnBehalfOf *string `json:"on_behalf_of,omitempty"`
	// NotYou: l'attore sarebbe tra chi decide il passo ma non può, e perché: «requested» (ha chiesto
	// l'approvazione) o «decided» (ne ha deciso un altro passo). Decidono gli altri o il loro sostituto;
	// con ByAdmin lo decide lo stesso lui, d'ufficio, perché amministra l'organizzazione.
	NotYou string `json:"not_you,omitempty"`
	// ByAdmin: l'attore può decidere il passo solo d'ufficio, da amministratore dell'organizzazione.
	ByAdmin bool `json:"by_admin,omitempty"`
	// Mode: «all» (devono firmare tutti), «any» (ne basta uno) o vuoto (richiesta aperta prima della scelta:
	// si chiude con una firma). Signed: chi ha già firmato un passo «tutti»; Missing: quante firme mancano;
	// Everyone: il passo si chiude solo quando hanno firmato tutti; YouSigned: l'attore ha già firmato.
	Mode      string   `json:"mode,omitempty"`
	Signed    []string `json:"signed,omitempty"`
	Missing   int      `json:"missing,omitempty"`
	Everyone  bool     `json:"everyone,omitempty"`
	YouSigned bool     `json:"you_signed,omitempty"`
	// ClimbedFrom: il passo è salito da questo livello (element, unit, unit_sub) perché lì nessuno poteva
	// firmare (signer_climb.go); ClimbedFromUnit è il nome dell'unità di quel livello.
	ClimbedFrom     string  `json:"climbed_from,omitempty"`
	ClimbedFromUnit *string `json:"climbed_from_unit,omitempty"`
}

// Yours: il passo tocca a chi guarda. Lo è anche quello che un amministratore decide d'ufficio perché ha chiesto lui
// l'approvazione pur essendo tra chi decide; non lo è il passo di altri, che può decidere ma non gli tocca.
func (v StepView) Yours() bool { return v.CanDecide && (!v.ByAdmin || v.NotYou != "") }

// RequestView è una richiesta di approvazione come la vede chi guarda la scheda: stato, passi con chi può decidere, scadenza e azioni consentite a chi guarda. Importi in centesimi.
type RequestView struct {
	ID          string     `json:"id"`
	Stage       string     `json:"stage"`
	Status      string     `json:"status"`
	AmountCents *int64     `json:"amount_cents"`
	RequestedAt time.Time  `json:"requested_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	Steps       []StepView `json:"steps"`
	// Subject: «stage_gate», «budget», «budget_transfer»…; RequestedBy: il nome di chi l'ha chiesta.
	Subject     string  `json:"subject"`
	RequestedBy *string `json:"requested_by"`
	// CanWithdraw: chi guarda può ritirare la richiesta (withdraw.go).
	CanWithdraw bool `json:"can_withdraw"`
	// DueAt e Overdue: scadenza della decisione, se l'iter ne prevede una (reminders.go).
	DueAt     *time.Time `json:"due_at"`
	Overdue   bool       `json:"overdue"`
	CanRemind bool       `json:"can_remind"`
	// RemindedAt: l'ultimo sollecito.
	RemindedAt *time.Time `json:"reminded_at"`
}

// ForElement elenca le richieste di approvazione di un elemento, la più recente prima.
func (s *Service) ForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) ([]RequestView, error) {
	rows, err := approvalsql.New(tx).RequestsOfElement(ctx, &elementID)
	if err != nil {
		return nil, err
	}
	return s.views(ctx, tx, actor, rows, elementID)
}

// ForRequest è la richiesta con i suoi passi, per chi la mostra fuori da un elemento (i trasferimenti tra aree); nil se
// non c'è o se è legata a un elemento.
func (s *Service) ForRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*RequestView, error) {
	rows, err := approvalsql.New(tx).LooseRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	reqs := make([]requestRow, len(rows))
	for i, r := range rows {
		reqs[i] = requestRow(r)
	}
	l, err := s.views(ctx, tx, actor, reqs, "")
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// requestRow è la riga di una richiesta come la leggono ForElement e ForRequest.
type requestRow = approvalsql.RequestsOfElementRow

// views completa le richieste lette con chi decide e cosa può fare chi guarda.
func (s *Service) views(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows []requestRow, elementID string) ([]RequestView, error) {
	selfRequested := map[string]bool{} // separazione dei compiti: chi ha chiesto non decide
	subjects, requesters := map[string]string{}, map[string]string{}
	reqs := make([]RequestView, 0, len(rows))
	for _, r := range rows {
		v := RequestView{ID: r.ID, Stage: r.Stage, Status: r.Status, AmountCents: r.AmountCents, RequestedAt: r.RequestedAt, ClosedAt: r.ClosedAt,
			Subject: r.Subject, RequestedBy: r.RequestedBy, DueAt: r.DueAt, RemindedAt: r.RemindedAt}
		selfRequested[v.ID] = s.separate[v.Subject] && r.RequestedByID != "" && r.RequestedByID == actor.MemberID
		subjects[v.ID], requesters[v.ID] = v.Subject, r.RequestedByID
		v.Overdue = v.Status == "pending" && v.DueAt != nil && v.DueAt.Before(time.Now())
		reqs = append(reqs, v)
	}
	for i := range reqs {
		steps, err := stepViews(ctx, tx, actor, reqs[i], elementID, selfRequested[reqs[i].ID])
		if err != nil {
			return nil, err
		}
		reqs[i].Steps = steps
	}
	if err := staleScope(ctx, tx, reqs, elementID); err != nil {
		return nil, err
	}
	if err := s.fillWithdraw(ctx, tx, actor, reqs, subjects, requesters, elementID); err != nil {
		return nil, err
	}
	if err := s.fillRemind(ctx, tx, actor, reqs, subjects, requesters, elementID); err != nil {
		return nil, err
	}
	return reqs, s.fillReassign(ctx, tx, actor, reqs)
}

// InboxItem è un passo che attende la decisione dell'attore.
type InboxItem struct {
	StepID      string    `json:"step_id"`
	ElementID   string    `json:"element_id"`
	ElementKey  string    `json:"element_key"`
	Title       string    `json:"title"`
	Stage       string    `json:"stage"`
	AmountCents *int64    `json:"amount_cents"`
	RequestedAt time.Time `json:"requested_at"`
	// InlineDecision: false se ogni organo che aspetta la decisione vuole prima l'apertura del pacchetto; senza un
	// elemento non c'è pacchetto da aprire.
	InlineDecision bool `json:"inline_decision"`
	// ApprovalSubject: «stage_gate», «budget», … o «timesheet». Una settimana di timesheet non ha
	// un elemento (ElementID e ElementKey sono vuoti, Title è il nome della persona): la apre
	// il timesheet della persona (TimesheetMember, TimesheetWeek). Nemmeno un trasferimento tra due aree
	// («budget_transfer», Title «Da → A»): si apre nel budget per area.
	ApprovalSubject string  `json:"approval_subject"`
	TimesheetMember *string `json:"timesheet_member"`
	TimesheetWeek   *string `json:"timesheet_week"`
	// ElementType: chiave del tipo dell'elemento (project, page…): il portale sceglie dove far firmare.
	ElementType string `json:"element_type"`
	// ByAdmin: l'attore è tra chi decide il passo ma ha chiesto lui l'approvazione (o ne ha deciso un altro
	// passo): lo decide d'ufficio, perché amministra l'organizzazione. Agli altri il passo non arriva.
	ByAdmin bool `json:"by_admin,omitempty"`
	// OnBehalfOf: nome di chi l'attore sostituisce, se il passo arriva solo per sostituzione (substitutes.go).
	OnBehalfOf *string `json:"on_behalf_of" db:"-"`
}

// Inbox: passi attivi che l'attore può decidere, direttamente o per delega.
// Gli assegnatari dei passi attivi sono già risolti (approval_step_assignees, migrazione
// 0004), quindi il costo dipende dai passi dell'attore, non da quelli del tenant.
func (s *Service) Inbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]InboxItem, error) {
	return s.assignedInbox(ctx, tx, actor, false)
}

// ChangeInbox esclude le decisioni d'ufficio e non perde un change dietro
// centinaia di altre pratiche nella coda generale.
func (s *Service) ChangeInbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]InboxItem, error) {
	return s.assignedInbox(ctx, tx, actor, true)
}

func (s *Service) assignedInbox(ctx context.Context, tx pgx.Tx, actor engine.Actor, changesOnly bool) ([]InboxItem, error) {
	rows, err := approvalsql.New(tx).AssignedInbox(ctx, approvalsql.AssignedInboxParams{MemberID: actor.MemberID,
		IncludeExcluded: AdminDecides(actor) && !changesOnly, ChangesOnly: changesOnly})
	if err != nil {
		return nil, err
	}
	// La decisione su un elemento di un modulo spento aspetta che il modulo si riaccenda: oggi non si potrebbe aprire.
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]InboxItem, 0, len(rows))
	for _, r := range rows {
		if modules.Hidden(off, r.ElementType) || (r.TimesheetMember != nil && off[modules.Timesheet]) {
			continue
		}
		out = append(out, InboxItem{StepID: r.StepID, ElementID: r.ElementID, ElementKey: r.ElementKey, Title: r.Title, Stage: r.Stage, AmountCents: r.AmountCents,
			RequestedAt: r.RequestedAt, InlineDecision: r.InlineDecision, ApprovalSubject: r.Subject, TimesheetMember: r.TimesheetMember,
			TimesheetWeek: r.TimesheetWeek, ElementType: r.ElementType, ByAdmin: r.Excluded})
	}
	if out, err = withoutPrepared(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	if out, err = markOnBehalf(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	return out, nil
}

// withoutPrepared toglie dalla casella i passi che l'attore non può decidere perché ha preparato ciò che si
// approva (RegisterPreparers: il budget), come farebbe Decide; a chi amministra restano, d'ufficio.
func withoutPrepared(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []InboxItem) ([]InboxItem, error) {
	out := items[:0]
	for _, it := range items {
		preparersMu.RLock()
		_, special := preparersSQL[it.ApprovalSubject]
		preparersMu.RUnlock()
		if special && !it.ByAdmin {
			why, err := excludedWhy(ctx, tx, it.StepID, actor.MemberID)
			if err != nil {
				return nil, err
			}
			if why != "" {
				if !AdminDecides(actor) {
					continue
				}
				it.ByAdmin = true
			}
		}
		out = append(out, it)
	}
	return out, nil
}
