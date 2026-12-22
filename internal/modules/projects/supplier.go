package projects

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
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
		it.ClaimProgress, err = ProgressFromClaims(row.Claims, row.ContractAmountCents)
		if err != nil {
			return err
		}
	}
	return nil
}

// supplierWP restituisce il work package (letto con i permessi dell'attore) e il suo progetto.
func (s *Service) supplierWP(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, error) {
	el, projectID, err := s.Item(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, "", engine.InvalidCode("validation.projects.not_work_package", "item", "SAL e deliverable stanno su un work package")
	}
	return el, projectID, nil
}

// supplierRights: chi pianifica (contratto, accettazione) e chi dichiara (SAL, consegne).
func supplierRights(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, wpID string) (plan, declare, contact bool, err error) {
	if plan, err = CanPlan(ctx, tx, actor, projectID); err != nil {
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
	return CanPlanPart(ctx, tx, actor, projectID, wpID)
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
	decide, err := CanDecide(ctx, tx, actor, projectID)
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
			Provider: sqlval.Deref(r.Provider), ServiceType: sqlval.Deref(r.ServiceType), StartDate: DateStr(contractDate(r.IcStartDate)),
			EndDate: DateStr(end), Currency: r.Currency, Expired: end != nil && end.Before(Today())}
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
		v.Claims = append(v.Claims, Claim{ID: r.EID, Key: r.Ref, Number: int(r.Number), PeriodEnd: DateStr(r.PeriodEnd), Percent: r.Percent,
			AmountCents: r.AmountCents, Status: r.Status, State: r.State, Note: r.Note, SubmittedBy: r.SubmittedBy, SubmittedAt: r.SubmittedAt,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote,
			RevokedBy: r.RevokedBy, RevokedAt: r.RevokedAt, RevokeNote: r.RevokeNote})
	}
	// Valore di ogni SAL: gli accettati in ordine, e per quello da accettare il valore che avrebbe.
	var acc []ClaimRow
	var accIdx []int
	var accepted int64
	for i, c := range v.Claims {
		if c.Status == "accepted" || c.Status == "submitted" {
			acc = append(acc, ClaimRow{Percent: c.Percent, Amount: c.AmountCents})
			accIdx = append(accIdx, i)
			vals := ClaimValues(acc, amount)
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
		v.Deliverables = append(v.Deliverables, Deliverable{ID: r.EID, Key: r.Ref, Title: r.Title, Status: r.Status, State: r.State, Due: DateStr(r.DueAt),
			MilestoneID: r.MilestoneID, Milestone: r.Milestone, DeliveredBy: r.DeliveredBy, DeliveredAt: r.DeliveredAt, DeliveryNote: r.DeliveryNote,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote,
			RevokedBy: r.RevokedBy, RevokedAt: r.RevokedAt, RevokeNote: r.RevokeNote})
	}
	rd := s.Reader(actor)
	for i := range v.Deliverables {
		d := &v.Deliverables[i]
		ok, err := rd.Can(ctx, tx, d.ID)
		if err != nil {
			return err
		}
		if !ok {
			d.Restricted, d.Title, d.DeliveryNote, d.DecisionNote, d.RevokeNote, d.Milestone = true, "", "", "", "", nil
		}
		if d.MilestoneID != nil && d.Milestone != nil {
			if ok, err := rd.Can(ctx, tx, *d.MilestoneID); err != nil {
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

// UpdateSupplier aggiorna i dati del fornitore di un work package (contratto, importo, valuta di tre lettere,
// contatto, se il fornitore dichiara i SAL). Serve poter pianificare il progetto; scrive attività e audit e
// restituisce la vista riletta.
func (s *Service) UpdateSupplier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in SupplierInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := CanPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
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
	if ok, err := s.Eng.CanRead(ctx, tx, actor.Brief(), provider); err != nil || !ok {
		return FirstErr(err, engine.NotFound("contract_id", "contract", "contratto inesistente"))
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
	if ok, err := CanPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	rows, err := suppliersql.New(tx).ContractOptions(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []ContractOption{}
	// Chi pianifica sceglie il contratto anche senza leggere fornitori e contratti (lettura per modulo): qui
	// passano riferimento, fornitore, tipo di servizio e date, non i costi.
	rd := s.Reader(actor.Brief())
	for _, r := range rows {
		end := contractDate(r.CEndDate)
		c := ContractOption{ID: r.CID, Reference: r.Reference, ProviderID: r.CProviderElementID, Provider: r.Title, ServiceType: r.ServiceType,
			StartDate: DateStr(contractDate(r.CStartDate)), EndDate: DateStr(end), Expired: end != nil && end.Before(Today())}
		if ok, err := rd.Can(ctx, tx, c.ProviderID); err != nil {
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
