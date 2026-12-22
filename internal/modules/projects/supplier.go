package projects

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Fornitori: un work package in
// modo «fornitore» ha un contratto (riferimento e importo), i deliverable da consegnare e
// accettare e i SAL. Il SAL dichiara la percentuale complessiva raggiunta oppure l'importo del
// periodo; lo accetta o lo respinge il PM, e solo i SAL accettati fanno salire l'avanzamento.
//
// Chi dichiara: il PM sempre; il contatto del fornitore (ruolo supplier_contact sul work
// package) solo se il work package lo prevede (supplier_updates). Il fornitore può così entrare
// come utente esterno, con il solo ruolo sul suo work package, oppure restare fuori da Regia.

// Contract è il contratto del work package. Importi solo a chi pianifica o decide, al contatto del
// fornitore e alla finanza (finance.read), che può annullare un'accettazione.
// Ref, AmountCents e Currency sono quelli che valgono: i dati scritti sul work package e, dove
// mancano, quelli del contratto collegato del registro ICT. OwnRef e OwnAmountCents sono
// quelli scritti sul work package.
type Contract struct {
	Ref            *string         `json:"ref"`
	AmountCents    *int64          `json:"amount_cents"`
	Currency       string          `json:"currency"`
	OwnRef         *string         `json:"own_ref"`
	OwnAmountCents *int64          `json:"own_amount_cents"`
	Linked         *LinkedContract `json:"linked"`
}

// LinkedContract è il contratto del registro ICT collegato al work package.
type LinkedContract struct {
	ID              string  `json:"id"`
	Reference       string  `json:"reference"`
	ProviderID      string  `json:"provider_id"`
	Provider        string  `json:"provider"`
	ServiceType     string  `json:"service_type"`
	StartDate       *string `json:"start_date"`
	EndDate         *string `json:"end_date"`
	AnnualCostCents *int64  `json:"annual_cost_cents"`
	Currency        *string `json:"currency"`
	Expired         bool    `json:"expired"`
}

// Claim è un SAL.
type Claim struct {
	ID           string   `json:"id"`
	Key          string   `json:"key"`
	Number       int      `json:"number"`
	PeriodEnd    *string  `json:"period_end"`
	Percent      *float64 `json:"percent"`
	AmountCents  *int64   `json:"amount_cents"`
	Status       string   `json:"status"` // submitted | accepted | rejected | withdrawn
	State        string   `json:"state"`
	Note         string   `json:"note"`
	SubmittedBy  *string  `json:"submitted_by"`
	SubmittedAt  string   `json:"submitted_at"`
	DecidedBy    *string  `json:"decided_by"`
	DecidedAt    *string  `json:"decided_at"`
	DecisionNote string   `json:"decision_note"`
	// Accettazione annullata: chi, quando e perché. Il SAL torna respinto e non conta più.
	RevokedBy  *string `json:"revoked_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokeNote string  `json:"revoke_note"`
	// Value: l'avanzamento del work package se questo SAL è (o fosse) l'ultimo accettato.
	Value *float64 `json:"value"`
}

// Deliverable è un deliverable del work package.
type Deliverable struct {
	ID           string  `json:"id"`
	Key          string  `json:"key"`
	Title        string  `json:"title"`
	Status       string  `json:"status"` // pending | delivered | accepted | rejected | cancelled
	State        string  `json:"state"`
	Due          *string `json:"due"`
	MilestoneID  *string `json:"milestone_id"`
	Milestone    *string `json:"milestone"`
	DeliveredBy  *string `json:"delivered_by"`
	DeliveredAt  *string `json:"delivered_at"`
	DeliveryNote string  `json:"delivery_note"`
	DecidedBy    *string `json:"decided_by"`
	DecidedAt    *string `json:"decided_at"`
	DecisionNote string  `json:"decision_note"`
	// Accettazione annullata: il deliverable torna da consegnare.
	RevokedBy  *string `json:"revoked_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokeNote string  `json:"revoke_note"`
	// Restricted: deliverable che l'attore non legge (senza titolo né note).
	Restricted bool `json:"restricted,omitempty"`
}

// Person è un membro citato (il contatto del fornitore). Invited: invitato, non ha ancora accettato.
type Person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Invited bool   `json:"invited"`
}

// SupplierView è la parte «fornitore» del work package.
type SupplierView struct {
	ItemID          string        `json:"item_id"`
	Mode            string        `json:"delivery_mode"`
	SupplierID      *string       `json:"supplier_id"`
	Supplier        *string       `json:"supplier"`
	SupplierUpdates bool          `json:"supplier_updates"`
	Contacts        []Person      `json:"contacts"`
	Contract        Contract      `json:"contract"`
	Claims          []Claim       `json:"claims"`
	Deliverables    []Deliverable `json:"deliverables"`
	Progress        float64       `json:"progress"`
	ProgressFrom    string        `json:"progress_source"`
	// AcceptedCents: somma degli importi dei SAL accettati (solo con gli importi visibili).
	AcceptedCents  *int64 `json:"accepted_cents"`
	AmountsVisible bool   `json:"amounts_visible"`
	// CanEdit: contratto, contatto, nuovi deliverable (chi pianifica il progetto).
	CanEdit bool `json:"can_edit"`
	// CanDecide: accettare o respingere SAL e deliverable (PM e PMO del progetto, projects.plan).
	CanDecide bool `json:"can_decide"`
	// CanRevoke: annullare un'accettazione data per errore (chi decide e la finanza).
	CanRevoke bool `json:"can_revoke"`
	// CanDeclare: dichiarare un SAL e consegnare un deliverable.
	CanDeclare bool `json:"can_declare"`
	// Su una parte non affidata a un fornitore i deliverable sono di chi la segue: li aggiunge e li consegna
	// (CanAddDeliverable, CanDeliver); li accetta chi coordina.
	CanAddDeliverable bool `json:"can_add_deliverable"`
	CanDeliver        bool `json:"can_deliver"`
}

// claimRow è un SAL accettato, per il calcolo dell'avanzamento.
type claimRow struct {
	Percent *float64
	Amount  *int64
}

// claimValues restituisce, SAL per SAL (in ordine di numero), l'avanzamento che quel SAL porta:
// la percentuale dichiarata, oppure gli importi accettati fin lì sul valore del contratto.
// Senza percentuale né contratto il SAL non dice nulla (nil).
func claimValues(claims []claimRow, contract *int64) []*float64 {
	out := make([]*float64, len(claims))
	var cum int64
	for i, c := range claims {
		if c.Amount != nil {
			cum += *c.Amount
		}
		switch {
		case c.Percent != nil:
			v := *c.Percent
			out[i] = &v
		case contract != nil && *contract > 0:
			v := math.Min(100, round1(float64(cum)*100/float64(*contract)))
			out[i] = &v
		}
	}
	return out
}

// claimProgress è l'avanzamento dai SAL accettati: il valore dell'ultimo che ne porta uno.
func claimProgress(claims []claimRow, contract *int64) *float64 {
	vals := claimValues(claims, contract)
	for i := len(vals) - 1; i >= 0; i-- {
		if vals[i] != nil {
			return vals[i]
		}
	}
	return nil
}

// loadSupplier aggiunge ai work package del fornitore SAL accettati, SAL da accettare e
// deliverable, per l'avanzamento (computeItemProgress) e le tabelle.
func loadSupplier(ctx context.Context, tx pgx.Tx, p *Plan) error {
	rows, err := suppliersql.New(tx).SupplierStats(ctx, p.Project.ID)
	if err != nil {
		return err
	}
	byID := make(map[string]suppliersql.SupplierStatsRow, len(rows))
	for _, row := range rows {
		byID[row.WElementID] = row
	}
	for i := range p.Items {
		it := &p.Items[i]
		row, ok := byID[it.ID]
		if !ok {
			continue
		}
		it.SupplierUpdates = row.SupplierUpdates
		it.ClaimsPending = int(row.Pending)
		it.Deliverables, it.DeliverablesAccepted = int(row.Deliverables), int(row.Accepted)
		it.claimProgress, err = progressFromClaims(row.Claims, row.ContractAmountCents)
		if err != nil {
			return err
		}
	}
	return nil
}

// supplierWP restituisce il work package (letto con i permessi dell'attore) e il suo progetto.
func (s *Service) supplierWP(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, error) {
	el, projectID, err := s.item(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, "", engine.InvalidCode("validation.projects.not_work_package", "item", "SAL e deliverable stanno su un work package")
	}
	return el, projectID, nil
}

func progressFromClaims(data []byte, contract *int64) (*float64, error) {
	var claims []claimRow
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, err
	}
	return claimProgress(claims, contract), nil
}

func readClaimProgress(ctx context.Context, tx pgx.Tx, wpID string) (*float64, error) {
	row, err := suppliersql.New(tx).ClaimProgress(ctx, wpID)
	if err != nil {
		return nil, err
	}
	return progressFromClaims(row.Claims, row.ContractAmountCents)
}

// supplierRights: chi pianifica (contratto, accettazione) e chi dichiara (SAL, consegne).
func supplierRights(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, wpID string) (plan, declare, contact bool, err error) {
	if plan, err = canPlan(ctx, tx, actor, projectID); err != nil {
		return
	}
	if contact, err = engine.HasRole(ctx, tx, wpID, actor.MemberID, []string{RoleSupplierContact}); err != nil {
		return
	}
	rights, err := suppliersql.New(tx).SupplierRights(ctx, wpID)
	if err != nil {
		return
	}
	declare = rights.DeliveryMode == ModeSupplier && (plan || contact && rights.SupplierUpdates)
	return
}

// followsOwnPart: l'attore segue la parte (o pianifica il progetto) e la parte non è affidata a un fornitore.
// Lì i deliverable sono di chi segue la parte: li aggiunge e li consegna.
func followsOwnPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, wpID string) (bool, error) {
	mode, err := suppliersql.New(tx).DeliveryMode(ctx, wpID)
	if err != nil {
		return false, err
	}
	if mode == ModeSupplier {
		return false, nil
	}
	return canPlanPart(ctx, tx, actor, projectID, wpID)
}

// Supplier restituisce contratto, SAL e deliverable del work package.
func (s *Service) Supplier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	plan, declare, contact, err := supplierRights(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, err
	}
	decide, err := canDecide(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	own, err := followsOwnPart(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, err
	}
	v := &SupplierView{ItemID: el.ID, Contacts: []Person{}, Claims: []Claim{}, Deliverables: []Deliverable{},
		CanEdit: plan, CanDecide: decide, CanRevoke: decide || actor.Has("finance.write"), CanDeclare: declare,
		CanAddDeliverable: plan || own, CanDeliver: declare || own,
		AmountsVisible: plan || decide || contact || actor.Has("finance.read")}
	q := suppliersql.New(tx)
	contract, err := q.SupplierContract(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	amount := v.applyContract(contract)
	contacts, err := q.Contacts(ctx, suppliersql.ContactsParams{ElementID: &el.ID, Key: sqlval.OptionalString(RoleSupplierContact)})
	if err != nil {
		return nil, err
	}
	for _, r := range contacts {
		v.Contacts = append(v.Contacts, Person{ID: r.MID, Name: r.DisplayName, Invited: r.Invited})
	}
	claims, err := q.Claims(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	v.applyClaims(claims, amount)
	deliverables, err := q.Deliverables(ctx, &el.ID)
	if err != nil {
		return nil, err
	}
	if err := s.applyDeliverables(ctx, tx, actor, v, deliverables); err != nil {
		return nil, err
	}
	iv, err := s.ItemView(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	v.Progress, v.ProgressFrom = iv.Progress, iv.ProgressFrom
	return v, nil
}

func contractDate(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// I SAL a importo usano il valore scritto sul work package, altrimenti il costo annuo del contratto ICT.
func (v *SupplierView) applyContract(r suppliersql.SupplierContractRow) *int64 {
	v.Mode, v.SupplierID, v.Supplier, v.SupplierUpdates = r.DeliveryMode, r.SupplierID, r.Title, r.SupplierUpdates
	v.Contract.OwnRef, v.Contract.Ref, v.Contract.Currency = r.ContractRef, r.ContractRef, r.ContractCurrency
	amount := r.ContractAmountCents
	if r.ContractID != nil {
		end := contractDate(r.IcEndDate)
		lc := &LinkedContract{ID: *r.ContractID, Reference: sqlval.Deref(r.Reference), ProviderID: sqlval.Deref(r.ProviderElementID),
			Provider: sqlval.Deref(r.Provider), ServiceType: sqlval.Deref(r.ServiceType), StartDate: dateStr(contractDate(r.IcStartDate)),
			EndDate: dateStr(end), Currency: r.Currency, Expired: end != nil && end.Before(today())}
		if v.AmountsVisible {
			lc.AnnualCostCents = r.AnnualCostCents
		}
		v.Contract.Linked = lc
		if v.Contract.Ref == nil {
			v.Contract.Ref = &lc.Reference
		}
		if amount == nil && r.AnnualCostCents != nil {
			amount = r.AnnualCostCents
			if r.Currency != nil {
				v.Contract.Currency = *r.Currency
			}
		}
	}
	if v.AmountsVisible {
		v.Contract.AmountCents, v.Contract.OwnAmountCents = amount, r.ContractAmountCents
	}
	return amount
}

func (v *SupplierView) applyClaims(rows []suppliersql.ClaimsRow, amount *int64) {
	for _, r := range rows {
		v.Claims = append(v.Claims, Claim{ID: r.EID, Key: r.Ref, Number: int(r.Number), PeriodEnd: dateStr(r.PeriodEnd), Percent: r.Percent,
			AmountCents: r.AmountCents, Status: r.Status, State: r.State, Note: r.Note, SubmittedBy: r.SubmittedBy, SubmittedAt: r.SubmittedAt,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote,
			RevokedBy: r.RevokedBy, RevokedAt: r.RevokedAt, RevokeNote: r.RevokeNote})
	}
	// Valore di ogni SAL: gli accettati in ordine, e per quello da accettare il valore che avrebbe.
	var acc []claimRow
	var accIdx []int
	var accepted int64
	for i, c := range v.Claims {
		if c.Status == "accepted" || c.Status == "submitted" {
			acc = append(acc, claimRow{Percent: c.Percent, Amount: c.AmountCents})
			accIdx = append(accIdx, i)
			vals := claimValues(acc, amount)
			v.Claims[i].Value = vals[len(vals)-1]
			if c.Status == "submitted" {
				acc, accIdx = acc[:len(acc)-1], accIdx[:len(accIdx)-1]
			} else if c.AmountCents != nil {
				accepted += *c.AmountCents
			}
		}
	}
	if v.AmountsVisible {
		v.AcceptedCents = &accepted
	} else {
		for i := range v.Claims {
			v.Claims[i].AmountCents = nil
			if v.Claims[i].Percent == nil {
				v.Claims[i].Value = nil // dedotto dall'importo: non si mostra a chi non vede gli importi
			}
		}
	}
}

func (s *Service) applyDeliverables(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *SupplierView, rows []suppliersql.DeliverablesRow) error {
	for _, r := range rows {
		v.Deliverables = append(v.Deliverables, Deliverable{ID: r.EID, Key: r.Ref, Title: r.Title, Status: r.Status, State: r.State, Due: dateStr(r.DueAt),
			MilestoneID: r.MilestoneID, Milestone: r.Milestone, DeliveredBy: r.DeliveredBy, DeliveredAt: r.DeliveredAt, DeliveryNote: r.DeliveryNote,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote,
			RevokedBy: r.RevokedBy, RevokedAt: r.RevokedAt, RevokeNote: r.RevokeNote})
	}
	rd := s.reader(actor)
	for i := range v.Deliverables {
		d := &v.Deliverables[i]
		ok, err := rd.can(ctx, tx, d.ID)
		if err != nil {
			return err
		}
		if !ok {
			d.Restricted, d.Title, d.DeliveryNote, d.DecisionNote, d.RevokeNote, d.Milestone = true, "", "", "", "", nil
		}
		if d.MilestoneID != nil && d.Milestone != nil {
			if ok, err := rd.can(ctx, tx, *d.MilestoneID); err != nil {
				return err
			} else if !ok {
				d.Milestone = nil
			}
		}
	}
	return nil
}

// SupplierInput modifica il contratto e le regole del work package del fornitore (chi pianifica).
// ContactID: il contatto del fornitore (sostituisce quello di prima; "" lo toglie).
type SupplierInput struct {
	SupplierUpdates *bool   `json:"supplier_updates"`
	ContractRef     *string `json:"contract_ref"`
	AmountCents     *int64  `json:"contract_amount_cents"`
	ClearAmount     bool    `json:"clear_amount"`
	Currency        *string `json:"contract_currency"`
	ContactID       *string `json:"contact_id"`
	// ContractID: il contratto del registro ICT; "" toglie il collegamento.
	ContractID *string `json:"contract_id"`
}

func (s *Service) UpdateSupplier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in SupplierInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if in.ContractRef != nil {
		r := strings.TrimSpace(*in.ContractRef)
		if len(r) > 200 {
			return nil, engine.TooLong("contract_ref", 200, "riferimento troppo lungo (massimo 200 caratteri)")
		}
		in.ContractRef = &r
	}
	if in.AmountCents != nil && *in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "contract_amount_cents", "non può essere negativo")
	}
	if in.Currency != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.Currency))
		if len(c) != 3 || strings.Trim(c, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return nil, engine.InvalidValue("contract_currency", "valuta non valida (tre lettere, per esempio EUR)")
		}
		in.Currency = &c
	}
	if in.ContractID != nil {
		if err := s.linkContract(ctx, tx, actor, el.ID, strings.TrimSpace(*in.ContractID)); err != nil {
			return nil, err
		}
	}
	if err := suppliersql.New(tx).UpdateSupplier(ctx, suppliersql.UpdateSupplierParams{ElementID: el.ID, SupplierUpdates: in.SupplierUpdates, ContractRef: in.ContractRef,
		ContractAmountCents: in.AmountCents, ClearAmount: &in.ClearAmount, ContractCurrency: in.Currency}); err != nil {
		return nil, err
	}
	if in.ContactID != nil {
		if err := s.setContact(ctx, tx, actor, el.ID, *in.ContactID); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "plan", "supplier", in, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.supplier.update", EntityType: TypeWorkPackage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, in); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}

// linkContract collega il work package a un contratto del registro ICT ("" lo scollega). Il
// contratto deve essere del fornitore del work package; se il work package non ha ancora un
// fornitore, prende quello del contratto.
func (s *Service) linkContract(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpID, contractID string) error {
	if contractID == "" {
		err := suppliersql.New(tx).ClearContract(ctx, wpID)
		return err
	}
	var provider string
	if engine.IsUUID(contractID) {
		provider, _ = suppliersql.New(tx).ProviderID(ctx, contractID)
	}
	if provider == "" {
		return engine.NotFound("contract_id", "contract", "contratto inesistente")
	}
	// Come nella scelta (ContractOptions): chi pianifica collega il contratto anche senza leggere i fornitori.
	if ok, err := s.eng.CanRead(ctx, tx, actor.Brief(), provider); err != nil || !ok {
		return firstErr(err, engine.NotFound("contract_id", "contract", "contratto inesistente"))
	}
	supplier, err := suppliersql.New(tx).SupplierID(ctx, wpID)
	if err != nil {
		return err
	}
	if supplier != nil && *supplier != provider {
		return engine.InvalidCode("validation.projects.contract_supplier", "contract_id", "il contratto è di un altro fornitore")
	}
	return suppliersql.New(tx).SetContract(ctx, suppliersql.SetContractParams{ElementID: wpID, ContractID: &contractID, SupplierID: &provider})
}

// ContractOption è un contratto del registro ICT che il work package può collegare.
type ContractOption struct {
	ID          string  `json:"id"`
	Reference   string  `json:"reference"`
	ProviderID  string  `json:"provider_id"`
	Provider    string  `json:"provider"`
	ServiceType string  `json:"service_type"`
	StartDate   *string `json:"start_date"`
	EndDate     *string `json:"end_date"`
	Expired     bool    `json:"expired"`
}

// ContractOptions elenca i contratti collegabili al work package: quelli del suo fornitore o,
// senza fornitore, tutti quelli dei fornitori che l'attore legge. Solo per chi pianifica.
func (s *Service) ContractOptions(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]ContractOption, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	rows, err := suppliersql.New(tx).ContractOptions(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []ContractOption{}
	// Chi pianifica sceglie il contratto anche senza leggere fornitori e contratti (lettura per modulo): qui
	// passano riferimento, fornitore, tipo di servizio e date, non i costi.
	rd := s.reader(actor.Brief())
	for _, r := range rows {
		end := contractDate(r.CEndDate)
		c := ContractOption{ID: r.CID, Reference: r.Reference, ProviderID: r.CProviderElementID, Provider: r.Title, ServiceType: r.ServiceType,
			StartDate: dateStr(contractDate(r.CStartDate)), EndDate: dateStr(end), Expired: end != nil && end.Before(today())}
		if ok, err := rd.can(ctx, tx, c.ProviderID); err != nil {
			return nil, err
		} else if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// setContact sostituisce il contatto del fornitore sul work package e lo porta sui SAL e sui
// deliverable già presenti, così li legge anche senza permessi sul resto del tenant.
func (s *Service) setContact(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpID, memberID string) error {
	if err := suppliersql.New(tx).ClearContacts(ctx, suppliersql.ClearContactsParams{ElementID: &wpID, Key: sqlval.OptionalString(RoleSupplierContact)}); err != nil {
		return err
	}
	if memberID == "" {
		return nil
	}
	if !engine.IsUUID(memberID) {
		return engine.InvalidCode("validation.member_not_found", "contact_id", "persona inesistente")
	}
	// Una persona invitata che non ha ancora accettato è già il contatto: il ruolo lo trova
	// quando entra. SetStakeholder vuole una persona attiva (e la avvisa, ma ancora non legge).
	status, err := suppliersql.New(tx).MemberStatus(ctx, memberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if status == "invited" {
		if err := suppliersql.New(tx).AddContact(ctx, suppliersql.AddContactParams{ElementID: &wpID, MemberID: &memberID, Key: sqlval.OptionalString(RoleSupplierContact)}); err != nil {
			return err
		}
	} else if err := engine.SetStakeholder(ctx, tx, actor, wpID, RoleSupplierContact, memberID, "", true); err != nil {
		return err
	}
	ids, err := suppliersql.New(tx).ContactChildren(ctx, &wpID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := shareContacts(ctx, tx, wpID, id); err != nil {
			return err
		}
	}
	return nil
}

// shareContacts dà ai contatti del fornitore del work package lo stesso ruolo sull'elemento figlio
// (SAL o deliverable), senza notifiche: lo vedono perché è del loro work package.
func shareContacts(ctx context.Context, tx pgx.Tx, wpID, childID string) error {
	return suppliersql.New(tx).ShareContacts(ctx, suppliersql.ShareContactsParams{WpID: &wpID, ChildID: &childID, Role: sqlval.OptionalString(RoleSupplierContact)})
}

// ClaimInput dichiara un SAL: percentuale complessiva raggiunta e/o importo del periodo.
// Accept (solo chi decide, canDecide): il PM inserisce e accetta insieme il SAL ricevuto fuori da Regia.
type ClaimInput struct {
	Percent     *float64 `json:"percent"`
	AmountCents *int64   `json:"amount_cents"`
	PeriodEnd   string   `json:"period_end"`
	Note        string   `json:"note"`
	Accept      bool     `json:"accept"`
}

// checkClaimAllowed controlla che chi dichiara possa farlo (e accettare, se lo chiede), che il work package sia affidato a un fornitore, che non ci sia già un SAL da accettare e che la percentuale non scenda; restituisce il periodo e lo stato dei SAL.
func (s *Service) checkClaimAllowed(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, projectID string, in ClaimInput) (*time.Time, suppliersql.ClaimStateRow, error) {
	var state0 suppliersql.ClaimStateRow
	_, declare, _, err := supplierRights(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, state0, err
	}
	decide := false
	if in.Accept {
		if decide, err = canDecide(ctx, tx, actor, projectID); err != nil {
			return nil, state0, err
		}
	}
	mode, err := suppliersql.New(tx).DeliveryMode(ctx, el.ID)
	if err != nil {
		return nil, state0, err
	}
	if mode != ModeSupplier {
		return nil, state0, engine.InvalidCode("validation.projects.not_supplier", "delivery_mode", "i SAL valgono solo per i work package affidati a un fornitore")
	}
	if !declare || in.Accept && !decide {
		return nil, state0, engine.ErrForbidden
	}
	period, err := claimPeriod(in)
	if err != nil {
		return nil, state0, err
	}
	state, err := suppliersql.New(tx).ClaimState(ctx, el.ID)
	if err != nil {
		return nil, state0, err
	}
	last := state.LastPercent
	if state.Exists {
		return nil, state0, engine.InvalidCode("validation.projects.claim_pending", "status", "c'è già un SAL da accettare: aspetta la decisione del PM")
	}
	if in.Percent != nil && last != nil && *in.Percent < *last {
		return nil, state0, engine.InvalidParam("validation.projects.claim_backwards", "percent", "percent", *last,
			"la percentuale è complessiva e non può scendere sotto l'ultimo SAL accettato (%v%%)", *last)
	}
	return period, state, nil
}

// CreateClaim dichiara un nuovo SAL del work package.
func (s *Service) CreateClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ClaimInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	period, state, err := s.checkClaimAllowed(ctx, tx, actor, el, projectID, in)
	if err != nil {
		return nil, err
	}
	next := int(state.NextNumber)
	var pct *float64
	if in.Percent != nil {
		v := math.Round(*in.Percent*100) / 100
		pct = &v
	}
	title := "SAL " + strconv.Itoa(next) + " · " + el.Title
	if len(title) > 500 {
		title = title[:500]
	}
	cl, err := s.eng.Create(ctx, tx, sysActor(actor), engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeProgressClaim, Title: title,
		BodyText: strings.TrimSpace(in.Note), ParentID: el.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := suppliersql.New(tx).AddClaim(ctx, suppliersql.AddClaimParams{ElementID: cl.ID, ProjectID: projectID, WorkPackageID: el.ID, Number: state.NextNumber,
		PeriodEnd: period, Percent: pct, AmountCents: in.AmountCents, Note: strings.TrimSpace(in.Note), SubmittedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, sysActor(actor), cl); err != nil {
		return nil, err
	}
	if err := shareContacts(ctx, tx, el.ID, cl.ID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "supplier", "claim", struct {
		Claim   string   `json:"claim"`
		Number  int      `json:"number"`
		Percent *float64 `json:"percent"`
	}{cl.Key, next, pct}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.claim.create", EntityType: TypeProgressClaim, EntityID: cl.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		WorkPackageID string   `json:"work_package_id"`
		Number        int      `json:"number"`
		Percent       *float64 `json:"percent"`
		AmountCents   *int64   `json:"amount_cents"`
	}{el.ID, next, pct, in.AmountCents}); err != nil {
		return nil, err
	}
	if in.Accept {
		if err := s.decideClaim(ctx, tx, actor, cl.ID, "accepted", ""); err != nil {
			return nil, err
		}
	} else if err := s.notifyPM(ctx, tx, actor, projectID, cl.ID, "claim_submitted", &claimNotice{WorkPackage: el.Key, Number: next}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}

// claimPeriod controlla i valori dichiarati nel SAL e ne legge la data di fine periodo, se indicata.
func claimPeriod(in ClaimInput) (*time.Time, error) {
	if in.Percent == nil && in.AmountCents == nil {
		return nil, engine.InvalidCode("validation.projects.claim_empty", "percent", "indica la percentuale raggiunta o l'importo del SAL")
	}
	if in.Percent != nil && (math.IsNaN(*in.Percent) || *in.Percent < 0 || *in.Percent > 100) {
		return nil, engine.InvalidCode("validation.projects.percent", "percent", "la percentuale va da 0 a 100")
	}
	if in.AmountCents != nil && *in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "non può essere negativo")
	}
	if len(in.Note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	if in.PeriodEnd == "" {
		return nil, nil
	}
	d, err := calendar.Parse(in.PeriodEnd)
	if err != nil {
		return nil, engine.DateInvalid("period_end", "data non valida, formato AAAA-MM-GG")
	}
	return &d, nil
}

// DecideClaim accetta o respinge il SAL dichiarato (il PM o il PMO del progetto, canDecide).
func (s *Service) DecideClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, outcome, note string) (*SupplierView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeProgressClaim {
		return nil, engine.ErrNotFound
	}
	parents, err := suppliersql.New(tx).ClaimParents(ctx, el.ID)
	projectID, wpID := parents.ProjectID, parents.WorkPackageID
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if ok, err := canDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if outcome != "accepted" && outcome != "rejected" {
		return nil, engine.InvalidValue("outcome", "esito non ammesso (accepted, rejected)")
	}
	if outcome == "rejected" && strings.TrimSpace(note) == "" {
		return nil, engine.InvalidCode("validation.projects.reason_required", "note", "spiega al fornitore perché il SAL è respinto")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	if err := s.decideClaim(ctx, tx, actor, el.ID, outcome, note); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// decideClaim registra l'esito. Il SAL accettato entra nello storico dell'avanzamento del work
// package (ext_plan_progress) con il valore che porta.
func (s *Service) decideClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, claimID, outcome, note string) error {
	tag, err := suppliersql.New(tx).DecideClaim(ctx, suppliersql.DecideClaimParams{ElementID: claimID, Status: outcome, DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: strings.TrimSpace(note)})
	if err != nil {
		return err
	}
	if tag == 0 {
		return engine.InvalidCode("validation.projects.claim_status", "status", "si decide solo un SAL dichiarato e non ancora deciso")
	}
	claim, err := suppliersql.New(tx).ClaimNumber(ctx, claimID)
	if err != nil {
		return err
	}
	wpID, number := claim.WorkPackageID, int(claim.Number)
	state := "Accettato"
	if outcome == "rejected" {
		state = "Respinto"
	}
	if err := forceState(ctx, tx, claimID, TypeProgressClaim, state); err != nil {
		return err
	}
	if outcome == "accepted" {
		v, err := readClaimProgress(ctx, tx, wpID)
		if err != nil {
			return err
		}
		if v != nil {
			if err := suppliersql.New(tx).AddProgress(ctx, suppliersql.AddProgressParams{ElementID: wpID, Percent: *v, Note: "SAL " + strconv.Itoa(number), MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
				return err
			}
		}
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "claim_"+outcome, struct {
		Number int    `json:"number"`
		Note   string `json:"note"`
	}{number, note}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.claim." + outcome, EntityType: TypeProgressClaim, EntityID: claimID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, decisionPayload{note})
}

// DeliverableInput crea un deliverable del work package (chi pianifica).
type DeliverableInput struct {
	Title       string `json:"title"`
	Due         string `json:"due"`
	MilestoneID string `json:"milestone_id"`
}

// deliverableDue legge la scadenza del nuovo deliverable (nil se non indicata).
func deliverableDue(in DeliverableInput) (*time.Time, error) {
	var due *time.Time
	if in.Due != "" {
		d, err := calendar.Parse(in.Due)
		if err != nil {
			return nil, engine.DateInvalid("due", "data non valida, formato AAAA-MM-GG")
		}
		due = &d
	}
	return due, nil
}

// deliverableMilestone risolve la milestone a cui collegare il deliverable (nil se non indicata); deve essere del progetto.
func deliverableMilestone(ctx context.Context, tx pgx.Tx, projectID string, in DeliverableInput) (*string, error) {
	var milestone *string
	if in.MilestoneID != "" {
		id := resolveID(ctx, tx, in.MilestoneID)
		pid, kind, err := itemProject(ctx, tx, id)
		if err != nil && !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
		if err != nil || pid != projectID || kind != TypeMilestone {
			return nil, engine.NotFound("milestone_id", "milestone", "milestone inesistente nel progetto")
		}
		milestone = &id
	}
	return milestone, nil
}

func (s *Service) CreateDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DeliverableInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil {
		return nil, err
	} else if !ok {
		if own, err := followsOwnPart(ctx, tx, actor, projectID, el.ID); err != nil || !own {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	due, err := deliverableDue(in)
	if err != nil {
		return nil, err
	}
	milestone, err := deliverableMilestone(ctx, tx, projectID, in)
	if err != nil {
		return nil, err
	}
	d, err := s.eng.Create(ctx, tx, sysActor(actor), engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeDeliverable, Title: title,
		ParentID: el.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if due != nil {
		if err := suppliersql.New(tx).SetDue(ctx, suppliersql.SetDueParams{ID: d.ID, StartAt: due}); err != nil {
			return nil, err
		}
	}
	if err := suppliersql.New(tx).AddDeliverable(ctx, suppliersql.AddDeliverableParams{ElementID: d.ID, ProjectID: projectID, WorkPackageID: &el.ID, MilestoneID: milestone}); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, sysActor(actor), d); err != nil {
		return nil, err
	}
	if err := shareContacts(ctx, tx, el.ID, d.ID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "supplier", "deliverable", deliverablePayload{d.Key}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable.create", EntityType: TypeDeliverable, EntityID: d.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		WorkPackageID string `json:"work_package_id"`
	}{el.ID}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}

// deliverableOf trova il deliverable e il suo work package.
func (s *Service) deliverableOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, string, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", "", err
	}
	if el.TypeKey != TypeDeliverable {
		return nil, "", "", engine.ErrNotFound
	}
	parents, err := suppliersql.New(tx).DeliverableParents(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", "", engine.ErrNotFound
		}
		return nil, "", "", err
	}
	if parents.WorkPackageID == nil {
		// Documento del piano documentale: lo stato segue la sua pagina (modulo pianodoc), non si consegna a mano.
		return nil, "", "", engine.InvalidCode("validation.projects.deliverable_internal", "ref", "lo stato di un documento del piano segue la sua pagina")
	}
	return el, parents.ProjectID, *parents.WorkPackageID, nil
}

// Deliver consegna il deliverable (contatto del fornitore, se il work package lo prevede, o PM).
func (s *Service) Deliver(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.deliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	_, declare, _, err := supplierRights(ctx, tx, actor, projectID, wpID)
	if err != nil {
		return nil, err
	}
	if !declare {
		if own, err := followsOwnPart(ctx, tx, actor, projectID, wpID); err != nil || !own {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	tag, err := suppliersql.New(tx).Deliver(ctx, suppliersql.DeliverParams{ElementID: el.ID, DeliveredBy: sqlval.OptionalString(actor.MemberID), DeliveryNote: strings.TrimSpace(note)})
	if err != nil {
		return nil, err
	}
	if tag == 0 {
		return nil, engine.InvalidCode("validation.projects.deliverable_status", "status", "si consegna solo un deliverable da consegnare o respinto")
	}
	if err := forceState(ctx, tx, el.ID, TypeDeliverable, "Consegnato"); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "delivered", deliveryPayload{el.Key, note}, nil); err != nil {
		return nil, err
	}
	if err := s.notifyPM(ctx, tx, actor, projectID, el.ID, "deliverable_delivered", &deliveryNotice{Deliverable: el.Key}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.deliverable.deliver", EntityType: TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// DecideDeliverable accetta o respinge il deliverable consegnato (il PM o il PMO, canDecide).
// Respinto, torna da consegnare.
func (s *Service) DecideDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, outcome, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.deliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if outcome != "accepted" && outcome != "rejected" {
		return nil, engine.InvalidValue("outcome", "esito non ammesso (accepted, rejected)")
	}
	if outcome == "rejected" && strings.TrimSpace(note) == "" {
		return nil, engine.InvalidCode("validation.projects.reason_required", "note", "spiega al fornitore perché il deliverable è respinto")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	tag, err := suppliersql.New(tx).DecideDeliverable(ctx, suppliersql.DecideDeliverableParams{ElementID: el.ID, Status: outcome, DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: strings.TrimSpace(note)})
	if err != nil {
		return nil, err
	}
	if tag == 0 {
		return nil, engine.InvalidCode("validation.projects.deliverable_status", "status", "si decide solo un deliverable consegnato")
	}
	state := "Accettato"
	if outcome == "rejected" {
		state = "Da consegnare"
	}
	if err := forceState(ctx, tx, el.ID, TypeDeliverable, state); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_"+outcome, deliveryPayload{el.Key, note}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable." + outcome, EntityType: TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, decisionPayload{note}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// supplierCancelled: «Ritira» sul SAL dichiarato o «Annulla» sul deliverable, dal processo.
func supplierCancelled(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	if el.TypeKey == TypeProgressClaim {
		err := suppliersql.New(tx).WithdrawClaim(ctx, el.ID)
		return err
	}
	err := suppliersql.New(tx).CancelDeliverable(ctx, el.ID)
	return err
}

// notifyPM avvisa i PM del progetto (SAL dichiarato, deliverable consegnato). Se il progetto non ha
// un PM l'avviso va al PMO del progetto: altrimenti non lo saprebbe nessuno.
func (s *Service) notifyPM(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, elementID, event string, payload interface{ setEvent(string, bool) }) error {
	holders := func(role string) (members, groups []string, err error) {
		rows, err := suppliersql.New(tx).RoleHolders(ctx, suppliersql.RoleHoldersParams{ElementID: &projectID, Key: &role})
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			m, g := row.MemberID, row.GroupID
			if m != nil {
				members = append(members, *m)
			}
			if g != nil {
				groups = append(groups, *g)
			}
		}
		return members, groups, nil
	}
	members, groups, err := holders("project_manager")
	if err != nil {
		return err
	}
	noPM := len(members) == 0 && len(groups) == 0
	if noPM {
		if members, groups, err = holders("pmo"); err != nil {
			return err
		}

	}
	if len(members) == 0 && len(groups) == 0 {
		return nil
	}
	payload.setEvent(event, noPM)
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: elementID, ActorID: actor.MemberID, Members: members, Groups: groups}, payload)
	return err
}
